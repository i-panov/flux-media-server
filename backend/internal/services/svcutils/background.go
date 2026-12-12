package svcutils

import (
	"errors"
	"log"
	"runtime/debug"
)

// ErrBackgroundStopped возвращают Submit/Start после Stop: новая задача
// всё равно не дождётся своей горутины.
var ErrBackgroundStopped = errors.New("service is stopping")

// ErrBackgroundPanic — текст ошибки задачи после паники. Значение паники
// уходит только в журнал: клиенту не нужны внутренние детали.
var ErrBackgroundPanic = errors.New("internal error")

// RecoverPanic перехватывает панику фоновой задачи: процесс живёт, а
// onPanic переводит задачу в ошибку — иначе она навсегда осталась бы
// «выполняющейся». Стек пишется в журнал: по одному значению паники
// причину не найти. Ставится первым defer'ом задачи.
func RecoverPanic(label string, onPanic func(any)) func() {
	return func() {
		r := recover()
		if r == nil {
			return
		}
		log.Printf("%s: panic in background job: %v\n%s", label, r, debug.Stack())
		if onPanic != nil {
			onPanic(r)
		}
	}
}
