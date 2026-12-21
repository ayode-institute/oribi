// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package assistant

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ayode-institute/oribi/internal/render"
)

// Event is one assistant state change delivered to the view.
type Event struct {
	Key     string
	Message Message
	Err     string
	Pending string
}

// Message is one conversation line.
type Message struct {
	ID      string
	Role    string
	Text    string
	Options []Option
}

// Manager owns the assistant processes for one Oribi run.
type Manager struct {
	config   Config
	mu       sync.Mutex
	sessions map[string]*Session
	events   chan Event
	closed   bool
}

// NewManager creates a manager for an enabled assistant config.
func NewManager(config Config) *Manager {
	return &Manager{config: config, sessions: map[string]*Session{}, events: make(chan Event, 32)}
}

// Events is the channel the TUI reads.
func (m *Manager) Events() <-chan Event { return m.events }

// Start launches an assistant for one question, or reopens the existing one.
func (m *Manager) Start(question render.Question) error {
	key := sessionKey(question)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errors.New("assistant manager is closed")
	}
	if session, known := m.sessions[key]; known && session.Alive() {
		last := session.LastMessage()
		m.mu.Unlock()
		if last != nil {
			m.events <- Event{Key: key, Message: *last}
		} else {
			m.events <- Event{Key: key, Pending: "waiting for the assistant's first answer…"}
		}
		return nil
	}
	m.mu.Unlock()
	m.events <- Event{Key: key, Pending: "starting"}
	go m.start(key, question)
	return nil
}

func (m *Manager) start(key string, question render.Question) {
	session, err := newSession(m.config, question)
	if err != nil {
		m.events <- Event{Key: key, Err: err.Error()}
		return
	}
	if err := session.start(); err != nil {
		session.Close()
		m.events <- Event{Key: key, Err: err.Error()}
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		session.Close()
		return
	}
	m.sessions[key] = session
	m.mu.Unlock()
	turn, err := session.NextTurn(context.Background())
	if err != nil {
		m.events <- Event{Key: key, Err: err.Error()}
		return
	}
	m.events <- Event{Key: key, Message: turn}
}

// Send delivers one user message and waits for the next assistant turn.
func (m *Manager) Send(question render.Question, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("assistant message is empty")
	}
	key := sessionKey(question)
	m.mu.Lock()
	session, ok := m.sessions[key]
	m.mu.Unlock()
	if !ok || !session.Alive() {
		return errors.New("assistant is not running")
	}
	if session.Turns() >= m.config.Assistant.MaxTurns {
		return fmt.Errorf("assistant reached its %d-turn limit", m.config.Assistant.MaxTurns)
	}
	session.AddTurn()
	m.events <- Event{Key: key, Pending: "assistant is thinking…"}
	go func() {
		if err := session.Steer(context.Background(), text); err != nil {
			m.events <- Event{Key: key, Err: err.Error()}
			return
		}
		turn, err := session.NextTurn(context.Background())
		if err != nil {
			m.events <- Event{Key: key, Err: err.Error()}
			return
		}
		m.events <- Event{Key: key, Message: turn}
	}()
	return nil
}

// RecordSelection records the option the operator chose, before the answer is
// submitted. The assistant's Klipspringer journal remains the execution record.
func (m *Manager) RecordSelection(question render.Question, option Option) {
	key := sessionKey(question)
	m.mu.Lock()
	session, ok := m.sessions[key]
	m.mu.Unlock()
	if !ok {
		return
	}
	session.appendConversation(map[string]any{
		"role": "selection", "label": option.Label, "answer": option.Answer,
	})
}

// Stop terminates one assistant session.
func (m *Manager) Stop(question render.Question) {
	key := sessionKey(question)
	m.mu.Lock()
	session, ok := m.sessions[key]
	delete(m.sessions, key)
	m.mu.Unlock()
	if ok {
		_ = session.Close()
	}
}

// Close stops every assistant session.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	sessions := make([]*Session, 0, len(m.sessions))
	for _, session := range m.sessions {
		sessions = append(sessions, session)
	}
	m.sessions = map[string]*Session{}
	m.mu.Unlock()
	for _, session := range sessions {
		_ = session.Close()
	}
}

func sessionKey(question render.Question) string {
	if question.CorrelationID != "" {
		return question.Issue + "\x00" + question.CorrelationID
	}
	if question.QuestionRecord != "" {
		return question.Issue + "\x00" + question.QuestionRecord
	}
	return question.Issue + "\x00" + question.Step + "\x00" + question.At
}

// Session is one running Klipspringer assistant.
type Session struct {
	config   Config
	question render.Question
	dir      string
	request  Request
	launch   string
	ready    string
	password string
	cmd      *exec.Cmd
	log      *os.File
	done     chan error
	client   *http.Client
	info     readyDoc
	mu       sync.Mutex
	turns    int
	last     *Message
	lastID   string
	closed   bool
}

type readyDoc struct {
	URL       string `json:"url"`
	SessionID string `json:"sessionID"`
	PID       int    `json:"pid"`
	Model     string `json:"model"`
}

func newSession(config Config, question render.Question) (*Session, error) {
	if !config.Assistant.Enabled {
		return nil, errors.New("assistant is not enabled")
	}
	if config.Assistant.Access == "read-only" {
		return nil, errors.New("read-only assistant access is not implemented")
	}
	request, err := LoadRequest(question)
	if err != nil {
		return nil, err
	}
	dir, err := assistantDir(question)
	if err != nil {
		return nil, err
	}
	role, err := os.ReadFile(config.Assistant.RoleDocument)
	if err != nil {
		return nil, fmt.Errorf("%w: role document %s: %v", ErrConfig, config.Assistant.RoleDocument, err)
	}
	instructions, err := WriteInstructions(filepath.Join(dir, "instructions"), config.Assistant.Role, role)
	if err != nil {
		return nil, err
	}
	promptPath := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(promptPath, []byte(BuildPrompt(question)), 0o600); err != nil {
		return nil, fmt.Errorf("write assistant prompt: %w", err)
	}
	options, err := request.BuildOptions(config, question, dir, instructions, promptPath)
	if err != nil {
		return nil, err
	}
	launchPath := filepath.Join(dir, "launch.json")
	launchRaw, err := json.MarshalIndent(map[string]any{
		"version": 1, "options": options, "parameters": map[string]any{},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(launchPath, append(launchRaw, '\n'), 0o600); err != nil {
		return nil, fmt.Errorf("write assistant launch: %w", err)
	}
	password, err := randomPassword()
	if err != nil {
		return nil, err
	}
	session := &Session{
		config: config, question: question, dir: dir, request: request,
		launch: launchPath, ready: filepath.Join(dir, "ready.json"),
		password: password, done: make(chan error, 1),
		client: &http.Client{Timeout: 15 * time.Second},
	}
	session.appendConversation(map[string]any{"role": "question", "text": question.Question})
	return session, nil
}

func (s *Session) start() error {
	binary := strings.TrimSpace(s.config.Assistant.Klipspringer)
	if binary == "" {
		binary = "klipspringer"
	}
	logPath := filepath.Join(s.dir, "supervisor.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open assistant supervisor log: %w", err)
	}
	s.log = logFile
	cmd := exec.Command(binary, "run", "--run-config", s.launch)
	cmd.Dir = s.request.ProjectDirectory
	cmd.Env = assistantEnvironment(os.Environ(), s.password)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("start assistant: %w", err)
	}
	s.cmd = cmd
	go func() { s.done <- cmd.Wait() }()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		info, err := readReady(s.ready)
		if err == nil {
			s.info = info
			return nil
		}
		select {
		case err := <-s.done:
			return fmt.Errorf("assistant exited before ready: %v%s", err, logTail(logPath))
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("assistant did not become ready within 90s%s", logTail(logPath))
}

// Steer delivers one user message into the running session.
func (s *Session) Steer(ctx context.Context, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("assistant message is empty")
	}
	body, _ := json.Marshal(map[string]any{"text": text, "delivery": "queue"})
	response, err := s.api(ctx, http.MethodPost, "/api/session/"+url.PathEscape(s.info.SessionID)+"/prompt", body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("assistant prompt failed (HTTP %d)", response.StatusCode)
	}
	s.appendConversation(map[string]any{"role": "user", "text": text})
	return nil
}

// NextTurn waits for a new completed assistant message.
func (s *Session) NextTurn(ctx context.Context) (Message, error) {
	limit := s.config.Assistant.TurnLimit()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		turn, id, pending, err := s.readTurn(ctx)
		if err != nil {
			return Message{}, err
		}
		if !pending && id != "" {
			s.mu.Lock()
			s.lastID = id
			s.last = &turn
			s.mu.Unlock()
			s.appendConversation(map[string]any{
				"role": "assistant", "text": turn.Text, "options": turn.Options, "messageId": id,
			})
			return turn, nil
		}
		select {
		case <-ctx.Done():
			return Message{}, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return Message{}, fmt.Errorf("assistant did not answer within %s", limit)
}

func (s *Session) readTurn(ctx context.Context) (Message, string, bool, error) {
	s.mu.Lock()
	since := s.lastID
	s.mu.Unlock()
	response, err := s.api(ctx, http.MethodGet, "/api/session/"+url.PathEscape(s.info.SessionID)+"/message?limit=32&order=desc&type=assistant", nil)
	if err != nil {
		return Message{}, "", true, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Message{}, "", true, fmt.Errorf("assistant message read failed (HTTP %d)", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return Message{}, "", true, err
	}
	var page struct {
		Data []struct {
			ID      string `json:"id"`
			Type    string `json:"type"`
			Finish  string `json:"finish"`
			Text    string `json:"text"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return Message{}, "", true, fmt.Errorf("assistant messages are not JSON: %v", err)
	}
	if len(page.Data) == 0 {
		return Message{}, "", true, nil
	}
	newest := page.Data[0]
	text := strings.TrimSpace(newest.Text)
	if text == "" {
		for _, part := range newest.Content {
			if part.Type == "text" {
				text += part.Text
			}
		}
		text = strings.TrimSpace(text)
	}
	switch newest.Finish {
	case "", "tool-calls":
		return Message{}, newest.ID, true, nil
	case "stop":
		if text == "" {
			return Message{}, "", true, errors.New("assistant completed a turn without text")
		}
		if newest.ID == since {
			return Message{}, newest.ID, true, nil
		}
		turn := ParseTurn(text)
		return Message{ID: newest.ID, Role: "assistant", Text: turn.Message, Options: turn.Options}, newest.ID, false, nil
	case "length":
		return Message{}, "", true, errors.New("assistant turn was truncated at the model output limit")
	case "error":
		return Message{}, "", true, errors.New("assistant turn ended with an error")
	default:
		return Message{}, "", true, fmt.Errorf("assistant turn ended with finish=%q", newest.Finish)
	}
}

func (s *Session) api(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.info.URL, "/")+path, reader)
	if err != nil {
		return nil, err
	}
	request.SetBasicAuth("opencode", s.password)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return s.client.Do(request)
}

// Close stops the assistant and its children.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	if s.log != nil {
		defer s.log.Close()
	}
	if s.cmd == nil || s.cmd.Process == nil {
		return nil
	}
	_ = s.cmd.Process.Signal(os.Interrupt)
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		_ = s.cmd.Process.Kill()
		<-s.done
	}
	return nil
}

// Alive reports whether the supervisor process is still running.
func (s *Session) Alive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.cmd != nil && s.cmd.Process != nil && s.cmd.ProcessState == nil
}

// LastMessage returns the most recent displayable turn.
func (s *Session) LastMessage() *Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		return nil
	}
	copy := *s.last
	return &copy
}

// Turns returns the number of user turns sent.
func (s *Session) Turns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turns
}

// AddTurn increments the turn count.
func (s *Session) AddTurn() {
	s.mu.Lock()
	s.turns++
	s.mu.Unlock()
}

func (s *Session) appendConversation(row map[string]any) {
	row["v"] = 1
	row["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
	raw, err := json.Marshal(row)
	if err != nil {
		return
	}
	file, err := os.OpenFile(filepath.Join(s.dir, "conversation.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_, _ = file.Write(append(raw, '\n'))
	_ = file.Close()
}

func readReady(path string) (readyDoc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return readyDoc{}, err
	}
	var info readyDoc
	if err := json.Unmarshal(raw, &info); err != nil {
		return readyDoc{}, err
	}
	if strings.TrimSpace(info.URL) == "" || strings.TrimSpace(info.SessionID) == "" || info.PID <= 0 {
		return readyDoc{}, errors.New("ready file carries no url, sessionID and pid")
	}
	return info, nil
}

// assistantEnvironment sets the one password Klipspringer reads, replacing any
// inherited value rather than leaving two keys for the child to choose between.
func assistantEnvironment(environment []string, password string) []string {
	out := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if strings.HasPrefix(entry, "KLIP_OPENCODE_PASSWORD=") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "KLIP_OPENCODE_PASSWORD="+password)
}

func randomPassword() (string, error) {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(data[:]), nil
}

func assistantDir(question render.Question) (string, error) {
	base := strings.TrimSpace(os.Getenv("XDG_STATE_HOME"))
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	name := time.Now().UTC().Format("20060102T150405.000000000Z")
	if question.Ticket > 0 {
		name += fmt.Sprintf("-%d", question.Ticket)
	}
	if question.CorrelationID != "" {
		short := question.CorrelationID
		if len(short) > 8 {
			short = short[:8]
		}
		name += "-" + short
	}
	dir := filepath.Join(base, "oribi", "assistant", name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func logTail(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	const window = 8 << 10
	offset := info.Size() - window
	if offset < 0 {
		offset = 0
	}
	if _, err := file.Seek(offset, 0); err != nil {
		return ""
	}
	data, _ := io.ReadAll(file)
	text := strings.TrimSpace(string(data))
	if len(text) > 2000 {
		text = text[len(text)-2000:]
	}
	if text == "" {
		return ""
	}
	return "\n" + text
}
