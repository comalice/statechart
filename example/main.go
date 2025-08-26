
package main

import (
        "context"
        "fmt"
        "log"
        "time"

        "github.com/comalice/statechart"
)

// Define our state and event types
type DoorState string
type DoorEvent string

const (
        // States
        Closed   DoorState = "closed"
        Opening  DoorState = "opening"
        Open     DoorState = "open"
        Closing  DoorState = "closing"
        Locked   DoorState = "locked"
        Unlocked DoorState = "unlocked"
)

const (
        // Events
        Lock      DoorEvent = "lock"
        Unlock    DoorEvent = "unlock"
        OpenDoor  DoorEvent = "open"
        CloseDoor DoorEvent = "close"
        Timer     DoorEvent = "timer"
)

// Context holds door-specific data
type DoorContext struct {
        IsLocked    bool
        OpenTime    time.Time
        CloseCount  int
        MaxOpens    int
}

func main() {
        // Create initial context
        ctx := context.Background()
        doorCtx := statechart.Context[DoorContext]{
                Value: DoorContext{
                        MaxOpens: 3,
                },
        }

        // Create runtime
        runtime := statechart.NewRuntime[DoorState, DoorEvent, DoorContext](doorCtx)

        // Add states
        closedState := runtime.AddState(statechart.StateID[DoorState]{Value: Closed}, statechart.CompositeState, statechart.StateID[DoorState]{})
        _ = runtime.AddState(statechart.StateID[DoorState]{Value: Locked}, statechart.SimpleState, statechart.StateID[DoorState]{Value: Closed})
        _ = runtime.AddState(statechart.StateID[DoorState]{Value: Unlocked}, statechart.SimpleState, statechart.StateID[DoorState]{Value: Closed})
        
        _ = runtime.AddState(statechart.StateID[DoorState]{Value: Opening}, statechart.SimpleState, statechart.StateID[DoorState]{})
        openState := runtime.AddState(statechart.StateID[DoorState]{Value: Open}, statechart.SimpleState, statechart.StateID[DoorState]{})
        _ = runtime.AddState(statechart.StateID[DoorState]{Value: Closing}, statechart.SimpleState, statechart.StateID[DoorState]{})

        // Add entry/exit actions
        closedState.OnEntry = func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                fmt.Println("Door is now closed")
                return nil
        }

        openState.OnEntry = func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                fmt.Println("Door is now open")
                (*context).Value.OpenTime = time.Now()
                return nil
        }

        openState.OnExit = func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                (*context).Value.CloseCount++
                fmt.Printf("Door closing (close count: %d)\n", (*context).Value.CloseCount)
                return nil
        }

        // Add transitions with guards and actions
        
        // Lock/unlock transitions
        runtime.AddTransition(
                statechart.StateID[DoorState]{Value: Unlocked},
                statechart.StateID[DoorState]{Value: Locked},
                statechart.EventType[DoorEvent]{Value: Lock},
                nil, // no guard
                func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                        (*context).Value.IsLocked = true
                        fmt.Println("Door locked")
                        return nil
                },
        )

        runtime.AddTransition(
                statechart.StateID[DoorState]{Value: Locked},
                statechart.StateID[DoorState]{Value: Unlocked},
                statechart.EventType[DoorEvent]{Value: Unlock},
                nil, // no guard
                func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                        (*context).Value.IsLocked = false
                        fmt.Println("Door unlocked")
                        return nil
                },
        )

        // Open door transition (only if unlocked)
        runtime.AddTransition(
                statechart.StateID[DoorState]{Value: Unlocked},
                statechart.StateID[DoorState]{Value: Opening},
                statechart.EventType[DoorEvent]{Value: OpenDoor},
                func(ctx context.Context, from statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) bool {
                        // Guard: can only open if not locked and haven't exceeded max opens
                        return !(*context).Value.IsLocked && (*context).Value.CloseCount < (*context).Value.MaxOpens
                },
                func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                        fmt.Println("Opening door...")
                        return nil
                },
        )

        // Opening -> Open (automatic)
        runtime.AddTransition(
                statechart.StateID[DoorState]{Value: Opening},
                statechart.StateID[DoorState]{Value: Open},
                statechart.EventType[DoorEvent]{Value: Timer},
                nil,
                nil,
        )

        // Close door transition
        runtime.AddTransition(
                statechart.StateID[DoorState]{Value: Open},
                statechart.StateID[DoorState]{Value: Closing},
                statechart.EventType[DoorEvent]{Value: CloseDoor},
                nil,
                func(ctx context.Context, from, to statechart.StateID[DoorState], event statechart.EventType[DoorEvent], context *statechart.Context[DoorContext]) error {
                        fmt.Println("Closing door...")
                        return nil
                },
        )

        // Closing -> Closed (automatic)
        runtime.AddTransition(
                statechart.StateID[DoorState]{Value: Closing},
                statechart.StateID[DoorState]{Value: Unlocked},
                statechart.EventType[DoorEvent]{Value: Timer},
                nil,
                nil,
        )

        // Set initial state and start
        if err := runtime.SetInitialState(statechart.StateID[DoorState]{Value: Unlocked}); err != nil {
                log.Fatal(err)
        }

        if err := runtime.Start(ctx); err != nil {
                log.Fatal(err)
        }

        // Demonstrate the statechart
        fmt.Println("=== Door Statechart Demo ===")
        fmt.Printf("Initial state: %v\n", runtime.GetCurrentState())
        fmt.Printf("Is in Closed state: %v\n", runtime.IsInState(statechart.StateID[DoorState]{Value: Closed}))

        // Test sequence
        events := []DoorEvent{
                Lock,      // Lock the door
                OpenDoor,  // Try to open (should fail due to guard)
                Unlock,    // Unlock
                OpenDoor,  // Open door
                Timer,     // Complete opening
                CloseDoor, // Close door
                Timer,     // Complete closing
                OpenDoor,  // Open again
                Timer,     // Complete opening
                CloseDoor, // Close again
                Timer,     // Complete closing
                OpenDoor,  // Open third time
                Timer,     // Complete opening
                CloseDoor, // Close third time
                Timer,     // Complete closing
                OpenDoor,  // Try to open fourth time (should fail due to guard)
        }

        for i, event := range events {
                fmt.Printf("\n--- Step %d: Sending event %v ---\n", i+1, event)
                if err := runtime.SendEvent(ctx, statechart.EventType[DoorEvent]{Value: event}); err != nil {
                        fmt.Printf("Error: %v\n", err)
                }
                fmt.Printf("Current state: %v\n", runtime.GetCurrentState())
                
                // Show context state
                doorCtx := runtime.GetContext()
                fmt.Printf("Context: Locked=%v, CloseCount=%d/%d\n", 
                        (*doorCtx).Value.IsLocked, (*doorCtx).Value.CloseCount, (*doorCtx).Value.MaxOpens)
        }

        // Stop the runtime
        if err := runtime.Stop(ctx); err != nil {
                log.Fatal(err)
        }

        fmt.Println("\n=== Demo Complete ===")
}
