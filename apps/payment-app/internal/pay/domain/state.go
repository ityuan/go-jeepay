package domain

import "fmt"

// PayState 数值属于原 Jeepay 对外协议的一部分。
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

// CanTransition 对应锁定版本 Jeepay 支付流程中实际持久化的状态迁移。
// 初始状态下同步返回成功/失败时，会在同一数据库事务中先执行 INIT->ING，
// 再执行 ING->SUCCESS/FAIL。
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
