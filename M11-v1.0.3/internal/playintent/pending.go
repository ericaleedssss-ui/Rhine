// Package playintent owns pending async playback selections on the UI thread.
// It does not load tracks or control playback; the caller provides the live
// account and player choice at the point where a result would be applied.
package playintent

import "netease-music-mygo/internal/accountscope"

// Request is a snapshot of one async playback selection.
type Request struct {
	generation uint64
	choice     int
	account    accountscope.Token
}

// InAccount also allows a feature to clear its own pending indicator when a
// request still belongs to its account but will no longer start playback.
func (r Request) InAccount(account accountscope.Token) bool { return r.account == account }

// Pending tracks the newest intent across all entry points. Use its zero
// value; it is owned by the UI thread and requests are scoped to this instance.
type Pending struct {
	generation uint64
	radio      string
	playlist   *playlist
}

type playlist struct {
	id  int64
	req Request
}

func (p *Pending) Begin(choice int, account accountscope.Token) Request {
	p.generation++
	p.radio = ""
	return Request{p.generation, choice, account}
}

// Latest checks just the intent. Consumers with additional playback rules
// (e.g. private shares) can provide their own playback validity check.
func (p *Pending) Latest(req Request) bool { return req.generation == p.generation }

func (p *Pending) Accept(req Request, choice int, account accountscope.Token) bool {
	return p.Latest(req) && req.choice == choice && req.InAccount(account)
}

func (p *Pending) StartRadio(name string, choice int, account accountscope.Token) Request {
	req := p.Begin(choice, account)
	p.radio = name
	return req
}

func (p *Pending) Radio() string { return p.radio }

func (p *Pending) CancelRadio() {
	if p.radio != "" {
		p.generation++
		p.radio = ""
	}
}

// FinishRadio retires the pending indicator for the current request even
// when a subsequent direct player choice means its songs must not play.
func (p *Pending) FinishRadio(req Request, choice int, account accountscope.Token) bool {
	if !p.Latest(req) {
		return false
	}
	p.radio = ""
	return p.Accept(req, choice, account)
}

func (p *Pending) StartPlaylist(id int64, choice int, account accountscope.Token) {
	p.playlist = &playlist{id, p.Begin(choice, account)}
}

func (p *Pending) takePlaylist(id int64) *playlist {
	if p.playlist == nil || p.playlist.id != id {
		return nil
	}
	start := p.playlist
	p.playlist = nil
	return start
}

func (p *Pending) FinishPlaylist(id int64, choice int, account accountscope.Token) bool {
	start := p.takePlaylist(id)
	return start != nil && p.Accept(start.req, choice, account)
}

func (p *Pending) DiscardPlaylist(id int64) { p.takePlaylist(id) }

func (p *Pending) ResetAccount() {
	p.playlist = nil
	p.CancelRadio()
}
