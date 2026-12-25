package tasks

// validTransitions adalah satu-satunya sumber kebenaran transisi status task
// (PRD §7.4). Status terminal tidak memiliki transisi keluar.
//
//	queued → running → (waiting_approval → running)* → completed | failed | cancelled
//	running/waiting_approval → interrupted (crash/exit)
//
// queued → cancelled diizinkan (task dibatalkan sebelum mulai).
var validTransitions = map[string]map[string]bool{
	StatusQueued: {
		StatusRunning:   true,
		StatusCancelled: true,
	},
	StatusRunning: {
		StatusWaitingApproval: true,
		StatusCompleted:       true,
		StatusFailed:          true,
		StatusCancelled:       true,
		StatusInterrupted:     true,
	},
	StatusWaitingApproval: {
		StatusRunning:     true,
		StatusFailed:      true,
		StatusCancelled:   true,
		StatusInterrupted: true,
	},
	StatusCompleted:   {},
	StatusFailed:      {},
	StatusCancelled:   {},
	StatusInterrupted: {},
}

// ValidStatus memeriksa apakah status dikenal.
func ValidStatus(status string) bool {
	_, ok := validTransitions[status]
	return ok
}

// IsTerminal memeriksa status akhir (tidak dapat bertransisi lagi).
func IsTerminal(status string) bool {
	switch status {
	case StatusCompleted, StatusFailed, StatusCancelled, StatusInterrupted:
		return true
	}
	return false
}

// CanTransition memeriksa apakah transisi from → to legal.
func CanTransition(from, to string) bool {
	if next, ok := validTransitions[from]; ok {
		return next[to]
	}
	return false
}

// ValidEngine memeriksa engine dikenal.
func ValidEngine(engine string) bool {
	switch engine {
	case EngineNative, EngineOpenCode, EngineAssistant:
		return true
	}
	return false
}
