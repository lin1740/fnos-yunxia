package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

// 仅协商窗口内存在。随机票据放请求体，避免落入网关 URL 日志。
type iceRound struct {
	sync.Mutex
	peer       *webrtc.PeerConnection
	user, role string
	local      []webrtc.ICECandidateInit
	received   int
	complete   bool
	ready      chan struct{}
}

var iceRounds sync.Map

func startIceRound(pc *webrtc.PeerConnection, r *http.Request) (string, *iceRound) {
	var key [24]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", nil
	}
	ticket := hex.EncodeToString(key[:])
	s, _ := getSession(r)
	round := &iceRound{peer: pc, user: s.User, role: s.Role, ready: make(chan struct{}, 1)}
	iceRounds.Store(ticket, round)
	time.AfterFunc(20*time.Second, func() {
		iceRounds.Delete(ticket)
		if st := pc.ConnectionState(); st == webrtc.PeerConnectionStateNew || st == webrtc.PeerConnectionStateConnecting {
			_ = pc.Close()
		}
	})
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		round.Lock()
		if c == nil {
			round.complete = true
		} else if len(round.local) < 96 {
			round.local = append(round.local, c.ToJSON())
		}
		round.Unlock()
		select {
		case round.ready <- struct{}{}:
		default:
		}
	})
	return ticket, round
}
func exchangeICE(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ticket     string
		Offset     int
		Candidates []webrtc.ICECandidateInit
		Done       bool
	}
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&in) != nil || len(in.Ticket) != 48 || len(in.Candidates) > 96 || in.Offset < 0 {
		http.Error(w, "invalid ice", 400)
		return
	}
	v, ok := iceRounds.Load(in.Ticket)
	if !ok {
		http.Error(w, "expired", 410)
		return
	}
	a := v.(*iceRound)
	s, ok := getSession(r)
	if !ok || a.user != s.User || a.role != s.Role {
		http.Error(w, "forbidden", 403)
		return
	}
	a.Lock()
	if in.Offset > len(a.local) || a.received+len(in.Candidates) > 96 {
		a.Unlock()
		http.Error(w, "ice limit", 400)
		return
	}
	a.received += len(in.Candidates)
	wait := in.Offset == len(a.local) && !a.complete && len(in.Candidates) == 0
	a.Unlock()
	for _, c := range in.Candidates {
		if len(c.Candidate) > 2048 || a.peer.AddICECandidate(c) != nil {
			http.Error(w, "candidate rejected", 400)
			return
		}
	}
	if wait {
		select {
		case <-a.ready:
		case <-time.After(240 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
	}
	a.Lock()
	candidates := append([]webrtc.ICECandidateInit{}, a.local[in.Offset:]...)
	complete := a.complete
	a.Unlock()
	if complete && in.Done {
		iceRounds.Delete(in.Ticket)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"candidates": candidates, "complete": complete})
}
