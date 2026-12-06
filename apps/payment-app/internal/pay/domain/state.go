package domain

import "fmt"

// PayState numeric values are part of the legacy Jeepay external contract.
type PayState uint8

const (
	PayInit PayState = iota
	PayInProgress
	PaySuccess
	PayFail
	PayCancel
	PayRefund
	PayClosed
)

type ChannelOutcome uint8

const (
	ChannelConfirmSuccess ChannelOutcome = iota + 1
	ChannelConfirmFail
	ChannelWaiting
	ChannelUnknown
	ChannelAPIReturnError
	ChannelSystemError
)

func (s PayState) Valid() bool {
	return s <= PayClosed
}

func (s PayState) Terminal() bool {
	switch s {
	case PaySuccess, PayFail, PayCancel, PayRefund, PayClosed:
		return true
	default:
		return false
	}
}

// CanTransition reflects the persisted transitions used by the pinned Jeepay
// payment flow. Initial synchronous success/failure is persisted as INIT->ING
// followed by ING->SUCCESS/FAIL in one DB transaction.
func CanTransition(from, to PayState) bool {
	if !from.Valid() || !to.Valid() {
		return false
	}
	if from == to {
		return true
	}
	switch from {
	case PayInit:
		return to == PayInProgress || to == PayClosed
	case PayInProgress:
		return to == PaySuccess || to == PayFail || to == PayClosed
	default:
		return false
	}
}

func TransitionPath(current PayState, outcome ChannelOutcome) ([]PayState, error) {
	if !current.Valid() {
		return nil, fmt.Errorf("unknown payment state %d", current)
	}
	if current != PayInit && current != PayInProgress {
		return nil, fmt.Errorf("payment state %d cannot accept a channel outcome", current)
	}

	var target PayState
	switch outcome {
	case ChannelConfirmSuccess:
		target = PaySuccess
	case ChannelConfirmFail:
		target = PayFail
	case ChannelWaiting, ChannelUnknown, ChannelAPIReturnError:
		target = PayInProgress
	case ChannelSystemError:
		return nil, nil // Legacy flow leaves the persisted order in its current state.
	default:
		return nil, fmt.Errorf("unknown channel outcome %d", outcome)
	}

	if target == current {
		return nil, nil
	}
	if current == PayInit && (target == PaySuccess || target == PayFail) {
		return []PayState{PayInProgress, target}, nil
	}
	if !CanTransition(current, target) {
		return nil, fmt.Errorf("invalid payment transition %d -> %d", current, target)
	}
	return []PayState{target}, nil
}
