package dialogue

import "errors"

// 领域错误定义
var (
	// Turn 相关错误
	ErrTurnInProgress         = errors.New("turn already in progress")
	ErrNoActiveTurn           = errors.New("no active turn")
	ErrCannotInterrupt        = errors.New("cannot interrupt turn in current state")
	ErrInvalidStateTransition = errors.New("invalid state transition")
	ErrTurnIncomplete         = errors.New("turn is incomplete, missing required data")

	// Dialogue 相关错误
	ErrDialogueEnded                 = errors.New("dialogue already ended")
	ErrDialogueNotStarted            = errors.New("dialogue not started")
	ErrInvalidDialogue               = errors.New("invalid dialogue")
	ErrDialogueSessionAlreadyStarted = errors.New("dialogue session already started")
)
