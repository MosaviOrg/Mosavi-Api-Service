package xerror

import (
	"errors"
	"testing"
)

func TestWithCause(t *testing.T) {
	cause := errors.New("db down")
	err := WithCause(FeedbackSaveFailure, cause)
	if err.Error() != FeedbackSaveFailure.Error() {
		t.Errorf("Error() = %q, want the coded text", err.Error())
	}
	var e *Error
	if !errors.As(err, &e) || e != FeedbackSaveFailure {
		t.Errorf("errors.As did not find the coded error first")
	}
	if !errors.Is(err, FeedbackSaveFailure) || !errors.Is(err, cause) {
		t.Error("errors.Is")
	}
	if CauseOf(err) != cause || CauseOf(FeedbackSaveFailure) != nil {
		t.Error("CauseOf")
	}
	if WithCause(FeedbackSaveFailure, nil) != error(FeedbackSaveFailure) {
		t.Error("nil cause must return the coded error itself")
	}
	if ClassOf(err) != ClassByCode {
		t.Error("ClassOf of WithCause")
	}
}

func TestWithClass(t *testing.T) {
	err := WithClass(DeleteUserFailed, ClassSuspicious, errors.New("bad signature"))
	if err.Error() != DeleteUserFailed.Error() || !errors.Is(err, DeleteUserFailed) {
		t.Error("coded error not kept")
	}
	if ClassOf(err) != ClassSuspicious || ClassOf(DeleteUserFailed) != ClassByCode {
		t.Error("ClassOf")
	}
}
