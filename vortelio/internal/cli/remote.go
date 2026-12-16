package cli

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"
)

const remoteUsage = "vortelio remote keygen | list URL | status URL | run URL llm/name:tag [--cpu] [--max-tokens N] [prompt] | connect [URL]"

type remoteClient struct {
	base, key string
	limit     int
	cpu       bool
}
type remoteCatalog struct {
	Models []struct{ Name, Tag, Type string }
}
type remoteMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func serverURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("enter a server address, e.g. http://192.168.1.20:11500")
	}
	return u.Scheme + "://" + u.Host, nil
}

func remoteCommand(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(remoteUsage)
		fmt.Println("Set VORTELIO_REMOTE_KEY or enter it when prompted. Use HTTP only on a trusted LAN.")
		return nil
	}
	op := args[0]
	if op == "keygen" && len(args) == 1 {
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return err
		}
		fmt.Println(base64.RawURLEncoding.EncodeToString(key[:]))
		return nil
	}
	if op == "connect" && len(args) == 1 {
		fmt.Print("\033[H\033[2JRemote server URL (blank to cancel): ")
		raw := strings.TrimSpace(readLineSimple())
		if raw == "" {
			return nil
		}
		args = append(args, raw)
	}
	if !((op == "run" && len(args) >= 3) || ((op == "status" || op == "list" || op == "connect") && len(args) == 2)) {
		return fmt.Errorf("usage: %s", remoteUsage)
	}
	base, err := serverURL(args[1])
	if err != nil {
		return err
	}
	key := strings.TrimSpace(os.Getenv("VORTELIO_REMOTE_KEY"))
	if key == "" && term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(os.Stderr, "Server key for ", base, ": ")
		secret, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		key = strings.TrimSpace(string(secret))
	}
	if key == "" {
		return fmt.Errorf("missing VORTELIO_REMOTE_KEY")
	}
	c := remoteClient{base: base, key: key}
	switch op {
	case "status":
		var info struct{ Name, Version, Hardware string }
		if err := c.get("/api/status", &info); err != nil {
			return err
		}
		if info.Name != "vortelio" {
			return fmt.Errorf("not a Vortelio server")
		}
		fmt.Println(base, terminalText(info.Version), terminalText(info.Hardware))
		return nil
	case "run":
		if len(args) > 3 && args[3] == "--cpu" {
			c.cpu = true
			args = append(args[:3], args[4:]...)
		}
		if len(args) > 3 && args[3] == "--max-tokens" {
			if len(args) < 5 {
				return fmt.Errorf("--max-tokens requires a number")
			}
			n, err := strconv.Atoi(args[4])
			if err != nil || n < 1 || n > 131072 {
				return fmt.Errorf("--max-tokens must be between 1 and 131072")
			}
			c.limit = n
			args = append(args[:3], args[5:]...)
		}
		return c.chat(args[2], strings.Join(args[3:], " "), os.Stdin, os.Stdout)
	}
	var list remoteCatalog
	if err := c.get("/api/models", &list); err != nil {
		return err
	}
	if list.Models == nil {
		return fmt.Errorf("not a Vortelio model catalog")
	}
	var refs []string
	for _, m := range list.Models {
		if m.Type == "llm" && m.Name != "" && m.Tag != "" {
			refs = append(refs, terminalText("llm/"+m.Name+":"+m.Tag))
		}
	}
	if len(refs) == 0 {
		return fmt.Errorf("no chat models on %s; run vortelio pull on the server", base)
	}
	if op == "list" {
		fmt.Println(strings.Join(refs, "\n"))
		return nil
	}
	for {
		i := selectMenu("Remote chat - "+base, refs)
		if i < 0 {
			return nil
		}
		mode := selectMenu("Server hardware", []string{"Automatic (GPU if available)", "CPU only"})
		if mode < 0 {
			continue
		}
		c.cpu = mode == 1
		if err := c.chat(refs[i], "", os.Stdin, os.Stdout); err != nil {
			return err
		}
	}
}

func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

func (c remoteClient) request(path string, payload any) (*http.Response, error) {
	method := "GET"
	var body io.Reader
	timeout := 12 * time.Second
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
		method = "POST"
		timeout = 30 * time.Minute
	}
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		defer res.Body.Close()
		if res.StatusCode == 401 {
			return nil, fmt.Errorf("server rejected the key (401)")
		}
		var msg struct{ Error string }
		json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&msg)
		return nil, fmt.Errorf("remote HTTP %d: %s", res.StatusCode, terminalText(msg.Error))
	}
	return res, nil
}

func (c remoteClient) get(path string, dst any) error {
	resp, err := c.request(path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(dst)
}

func (c remoteClient) chat(model, prompt string, in io.Reader, out io.Writer) error {
	interactive := prompt == ""
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var history []remoteMessage
	if interactive {
		fmt.Fprintf(out, "%s | %s | /clear, /exit\n", c.base, model)
	}
	for {
		if interactive {
			fmt.Fprint(out, "> ")
			if !scanner.Scan() {
				return scanner.Err()
			}
			prompt = strings.TrimSpace(scanner.Text())
			switch prompt {
			case "":
				continue
			case "/exit", "/quit":
				return nil
			case "/clear":
				history = nil
				continue
			}
		}
		answer, err := c.generate(model, prompt, history, out)
		fmt.Fprintln(out)
		if err != nil || !interactive {
			return err
		}
		history = append(history, remoteMessage{"user", prompt}, remoteMessage{"assistant", answer})
		if len(history) > 40 {
			history = history[len(history)-40:]
		}
	}
}

func (c remoteClient) generate(model, prompt string, history []remoteMessage, out io.Writer) (string, error) {
	payload := map[string]any{"model": model, "prompt": prompt, "messages": history, "stream": true, "incognito": true}
	if c.cpu {
		payload["force_cpu"] = true
	}
	if c.limit > 0 {
		payload["options"] = map[string]int{"num_predict": c.limit}
	}
	resp, err := c.request("/api/generate", payload)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64<<20))
	var answer strings.Builder
	for {
		var part struct {
			Response, Error string
			Done            bool
		}
		if err := decoder.Decode(&part); err != nil {
			return "", fmt.Errorf("interrupted remote stream: %w", err)
		}
		if part.Error != "" {
			return "", fmt.Errorf("remote: %s", terminalText(part.Error))
		}
		if part.Response != "" {
			text := terminalText(part.Response)
			answer.WriteString(text)
			if _, err := io.WriteString(out, text); err != nil {
				return "", err
			}
		}
		if part.Done {
			if answer.Len() == 0 {
				return "", fmt.Errorf("no text returned; try a higher token limit")
			}
			return answer.String(), nil
		}
	}
}
