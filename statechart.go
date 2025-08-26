
// Package statechart provides a minimal, generic statechart implementation (~200 LOC)
// supporting hierarchical states, parallel states, history states, guards, and actions.
package statechart

import (
        "context"
        "fmt"
        "sync"
)

// Generic wrapper types for type safety
type StateID[S comparable] struct{ Value S }
type EventType[E comparable] struct{ Value E }
type Context[C any] struct{ Value C }

// StateType defines the type of state
type StateType int
const (
        SimpleState StateType = iota
        CompositeState
        ParallelState
        HistoryState
)

// Function types for guards and actions
type Guard[S comparable, E comparable, C any] func(ctx context.Context, from StateID[S], event EventType[E], context *Context[C]) bool
type Action[S comparable, E comparable, C any] func(ctx context.Context, from, to StateID[S], event EventType[E], context *Context[C]) error

// State represents a state in the statechart
type State[S comparable, E comparable, C any] struct {
        ID        StateID[S]
        Type      StateType
        Parent    *State[S, E, C]
        Children  []*State[S, E, C]
        OnEntry   Action[S, E, C]
        OnExit    Action[S, E, C]
        LastChild *State[S, E, C] // For history states
}

// Transition represents a state transition
type Transition[S comparable, E comparable, C any] struct {
        From   StateID[S]
        To     StateID[S]
        Event  EventType[E]
        Guard  Guard[S, E, C]
        Action Action[S, E, C]
}

// Runtime represents the statechart runtime engine
type Runtime[S comparable, E comparable, C any] struct {
        mu           sync.RWMutex
        states       map[StateID[S]]*State[S, E, C]
        transitions  []*Transition[S, E, C]
        currentState *State[S, E, C]
        context      *Context[C]
        running      bool
}

// NewRuntime creates a new statechart runtime
func NewRuntime[S comparable, E comparable, C any](initialContext Context[C]) *Runtime[S, E, C] {
        return &Runtime[S, E, C]{
                states:      make(map[StateID[S]]*State[S, E, C]),
                transitions: make([]*Transition[S, E, C], 0),
                context:     &initialContext,
        }
}

// AddState adds a state to the statechart
func (r *Runtime[S, E, C]) AddState(id StateID[S], stateType StateType, parent StateID[S]) *State[S, E, C] {
        r.mu.Lock()
        defer r.mu.Unlock()
        
        state := &State[S, E, C]{ID: id, Type: stateType, Children: make([]*State[S, E, C], 0)}
        
        var zeroStateID StateID[S]
        if parent != zeroStateID {
                if parentState, exists := r.states[parent]; exists {
                        state.Parent = parentState
                        parentState.Children = append(parentState.Children, state)
                }
        }
        
        r.states[id] = state
        return state
}

// AddTransition adds a transition between states
func (r *Runtime[S, E, C]) AddTransition(from, to StateID[S], event EventType[E], guard Guard[S, E, C], action Action[S, E, C]) {
        r.mu.Lock()
        defer r.mu.Unlock()
        r.transitions = append(r.transitions, &Transition[S, E, C]{From: from, To: to, Event: event, Guard: guard, Action: action})
}

// SetInitialState sets the initial state
func (r *Runtime[S, E, C]) SetInitialState(id StateID[S]) error {
        r.mu.Lock()
        defer r.mu.Unlock()
        
        state, exists := r.states[id]
        if !exists {
                return fmt.Errorf("state %v not found", id)
        }
        r.currentState = state
        return nil
}

// Start starts the statechart runtime
func (r *Runtime[S, E, C]) Start(ctx context.Context) error {
        r.mu.Lock()
        defer r.mu.Unlock()
        
        if r.currentState == nil {
                return fmt.Errorf("no initial state set")
        }
        r.running = true
        return r.enterState(ctx, r.currentState)
}

// SendEvent sends an event to the statechart
func (r *Runtime[S, E, C]) SendEvent(ctx context.Context, event EventType[E]) error {
        r.mu.Lock()
        defer r.mu.Unlock()
        
        if !r.running {
                return fmt.Errorf("runtime not started")
        }
        
        // Find applicable transition from current state and ancestors
        currentState := r.currentState
        for currentState != nil {
                for _, transition := range r.transitions {
                        if transition.From == currentState.ID && transition.Event == event {
                                if transition.Guard == nil || transition.Guard(ctx, transition.From, event, r.context) {
                                        return r.executeTransition(ctx, transition)
                                }
                        }
                }
                currentState = currentState.Parent
        }
        return nil // No transition found, ignore event
}

// executeTransition executes a state transition
func (r *Runtime[S, E, C]) executeTransition(ctx context.Context, transition *Transition[S, E, C]) error {
        toState, exists := r.states[transition.To]
        if !exists {
                return fmt.Errorf("target state %v not found", transition.To)
        }
        
        // Exit current state
        if err := r.exitState(ctx, r.currentState); err != nil {
                return err
        }
        
        // Execute transition action
        if transition.Action != nil {
                if err := transition.Action(ctx, transition.From, transition.To, transition.Event, r.context); err != nil {
                        return err
                }
        }
        
        // Update current state and enter new state
        r.currentState = toState
        return r.enterState(ctx, toState)
}

// enterState enters a state and its hierarchy
func (r *Runtime[S, E, C]) enterState(ctx context.Context, state *State[S, E, C]) error {
        // Execute entry action
        if state.OnEntry != nil {
                var zeroStateID StateID[S]
                var zeroEventType EventType[E]
                if err := state.OnEntry(ctx, zeroStateID, state.ID, zeroEventType, r.context); err != nil {
                        return err
                }
        }
        
        // Handle different state types
        switch state.Type {
        case HistoryState:
                if state.LastChild != nil {
                        return r.enterState(ctx, state.LastChild)
                }
        case CompositeState:
                if len(state.Children) > 0 {
                        return r.enterState(ctx, state.Children[0])
                }
        case ParallelState:
                for _, child := range state.Children {
                        if err := r.enterState(ctx, child); err != nil {
                                return err
                        }
                }
        }
        return nil
}

// exitState exits a state and its hierarchy
func (r *Runtime[S, E, C]) exitState(ctx context.Context, state *State[S, E, C]) error {
        // Save history for parent composite states
        if state.Parent != nil && state.Parent.Type == CompositeState {
                state.Parent.LastChild = state
        }
        
        // Exit children first
        for _, child := range state.Children {
                if err := r.exitState(ctx, child); err != nil {
                        return err
                }
        }
        
        // Execute exit action
        if state.OnExit != nil {
                var zeroStateID StateID[S]
                var zeroEventType EventType[E]
                if err := state.OnExit(ctx, state.ID, zeroStateID, zeroEventType, r.context); err != nil {
                        return err
                }
        }
        return nil
}

// GetCurrentState returns the current state ID
func (r *Runtime[S, E, C]) GetCurrentState() StateID[S] {
        r.mu.RLock()
        defer r.mu.RUnlock()
        
        if r.currentState == nil {
                var zeroStateID StateID[S]
                return zeroStateID
        }
        return r.currentState.ID
}

// GetContext returns the current context
func (r *Runtime[S, E, C]) GetContext() *Context[C] {
        r.mu.RLock()
        defer r.mu.RUnlock()
        return r.context
}

// IsInState checks if the statechart is currently in the specified state (including ancestors)
func (r *Runtime[S, E, C]) IsInState(id StateID[S]) bool {
        r.mu.RLock()
        defer r.mu.RUnlock()
        
        current := r.currentState
        for current != nil {
                if current.ID == id {
                        return true
                }
                current = current.Parent
        }
        return false
}

// Stop stops the statechart runtime
func (r *Runtime[S, E, C]) Stop(ctx context.Context) error {
        r.mu.Lock()
        defer r.mu.Unlock()
        
        if !r.running {
                return nil
        }
        r.running = false
        
        if r.currentState != nil {
                return r.exitState(ctx, r.currentState)
        }
        return nil
}
