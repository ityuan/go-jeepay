package domain

import "testing"

func TestInitialChannelOutcomeUsesLegacyIntermediateState(t *testing.T) {
	path, err := TransitionPath(PayInit, ChannelConfirmSuccess)
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 2 || path[0] != PayInProgress || path[1] != PaySuccess {
		t.Fatalf("unexpected transition path: %#v", path)
	}
}

func TestInProgressChannelOutcomes(t *testing.T) {
	path, err := TransitionPath(PayInProgress, ChannelConfirmFail)
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 1 || path[0] != PayFail {
		t.Fatalf("unexpected transition path: %#v", path)
	}
}

func TestSystemErrorLeavesOrderUnchanged(t *testing.T) {
	path, err := TransitionPath(PayInit, ChannelSystemError)
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 0 {
		t.Fatalf("system error must not advance payment state: %#v", path)
	}
}

func TestClosedOrderIsTerminal(t *testing.T) {
	if CanTransition(PayClosed, PaySuccess) {
		t.Fatal("closed order must not transition to success")
	}
}
