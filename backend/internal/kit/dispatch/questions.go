package dispatch

import (
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"time"
)

// questionType is a type of question as a declaration names it: its key,
// its name, a test of whether a value is of it, and its answer's type.
type questionType struct {
	key    string
	name   string
	is     func(v Keyed) bool
	answer answerType
}

// questionOf names the type Q, answered with A.
func questionOf[Q Keyed, A any]() questionType {
	var zero Q
	return questionType{
		key:    zero.DispatchKey(),
		name:   typeName[Q](),
		is:     func(v Keyed) bool { _, ok := v.(Q); return ok },
		answer: answerOf[A](),
	}
}

// answerType names a type of answer: its name, a test of whether a value
// is of it, and a test of whether another answerType names the same type.
type answerType struct {
	name    string
	is      func(v any) bool
	matches func(t answerType) bool
}

// answerOf names the type A.
func answerOf[A any]() answerType {
	return answerType{
		name:    typeName[A](),
		is:      func(v any) bool { _, ok := v.(A); return ok },
		matches: func(t answerType) bool { var zero A; return t.is(zero) },
	}
}

// Asker asks questions through a dispatcher, with Ask. Only
// (*Dispatcher).Asker hands one out, as a pointer. A service takes an
// *Asker in New to ask, and binds each question it asks once, as a method
// value, such as
// asker.Ask[contract.IsSessionActive, contract.IsSessionActiveAnswer].
type Asker struct {
	d *Dispatcher
}

// Asker returns the Asker that asks through d, the same one every time.
func (d *Dispatcher) Asker() *Asker {
	return &d.asker
}

// Question names a type of question and the type of its answer, as a
// service declares it asks it.
type Question struct {
	typ questionType
	// matches reports whether the owner's type, t, is the question's.
	matches func(t questionType) bool
}

// QuestionOf names the question type Q, answered with A.
func QuestionOf[Q Keyed, A any]() Question {
	return Question{
		typ:     questionOf[Q, A](),
		matches: func(t questionType) bool { var zero Q; return t.is(zero) },
	}
}

// String returns the question's key and its answer's type, such as
// "identity.is_session_active, answered with contract.IsSessionActiveAnswer".
func (q Question) String() string {
	return q.typ.key + ", answered with " + q.typ.answer.name
}

// Answer binds an answerer to a type of question, as a service declares it
// answers it.
type Answer struct {
	typ    questionType
	handle func(ctx context.Context, q Keyed) (any, error)
}

// Answering binds h to the questions of type Q, answered with A, which
// are inferred from h. h may take limit for each answer: its context is the
// asker's, and also ends after limit, since an asker's may have no end of its
// own (ADR 0077). A question of Q's key that isn't a Q, such as a pointer to
// one, fails h's type assertion: Ask recovers the panic and returns it as an
// error. Answering panics when limit isn't positive, which is a wiring
// mistake: every answer would fail at once.
func Answering[Q Keyed, A any](h func(ctx context.Context, q Q) (A, error), limit time.Duration) Answer {
	if limit <= 0 {
		panic("dispatch: Answering with a limit that isn't positive")
	}
	return Answer{
		typ: questionOf[Q, A](),
		handle: func(ctx context.Context, q Keyed) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			return h(ctx, q.(Q))
		},
	}
}

// Ask asks q of the one answerer of its key and returns the answerer's
// answer or its error, which the asker handles. The answerer gets ctx,
// cancellation included, with the limit Answering gave the answer: the asker
// waits for the answer, so once it has gone, the work behind the answer
// stops too. A panicking answerer is logged at error with its stack, and its
// panic returned as an error, as is a q of the key that isn't of the
// answerer's type, such as a pointer to one. Ask panics before the
// dispatcher is checked, for a question no service declared it asks with an
// answer of type A, and on an Asker that Dispatcher.Asker didn't hand out,
// which has no dispatcher: each is a wiring mistake.
func (a *Asker) Ask[Q Keyed, A any](ctx context.Context, q Q) (A, error) {
	if a == nil || a.d == nil {
		panic("dispatch: Ask on an Asker not made by Dispatcher.Asker")
	}
	a.d.mustBeChecked("Ask")
	answer, err := a.d.ask(ctx, q, answerOf[A]())
	if err != nil {
		var zero A
		return zero, err
	}
	// Check made sure the answerer answers with A.
	return answer.(A), nil
}

// answerer is the service that claimed a question's key, the one that
// answers it, with the type askers must match, and its handler.
type answerer struct {
	service string
	typ     questionType
	handle  func(ctx context.Context, q Keyed) (any, error)
}

// asker is a registered question and the service that asks it.
type asker struct {
	service string
	q       Question
}

// same reports whether a and b are one service asking one type of question
// for one type of answer.
func (a asker) same(b asker) bool {
	return a.service == b.service && a.q.matches(b.q.typ) && a.q.typ.answer.matches(b.q.typ.answer)
}

// ask asks q of the one answerer of its key, and returns its answer, of
// answer's type, or its error. Ask calls it, so no other package can.
func (d *Dispatcher) ask(ctx context.Context, q Keyed, answer answerType) (_ any, err error) {
	key := q.DispatchKey()
	if !slices.ContainsFunc(d.askers[key], func(a asker) bool { return answer.matches(a.q.typ.answer) }) {
		panic("dispatch: Ask of " + key + " for an answer of " + answer.name + ", which no service declared it asks")
	}
	// Check made sure an asked question's key is owned by its answerer,
	// which answers with the type its askers declared.
	a := d.answerers[key]
	defer func() {
		if p := recover(); p != nil {
			d.log.ErrorContext(ctx, "Answerer panicked",
				"question", key, "answerer", a.service, "panic", p, "stack", string(debug.Stack()))
			err = fmt.Errorf("dispatch: answerer %s of %s panicked: %v", a.service, key, p)
		}
	}()
	return a.handle(ctx, q)
}
