package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/local/gemini-dev-gateway/internal/security"
)

const DefaultStdioEndpoint = "http://127.0.0.1:8770/mcp"

// StdioProxyOptions configures the stdio-to-Streamable-HTTP MCP bridge.
type StdioProxyOptions struct {
	Endpoint     string
	AuthTokenEnv string
	ClientName   string
	HTTPClient   *http.Client
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
}

type rpcErrorResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   rpcErrorBody    `json:"error"`
}

type rpcErrorBody struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MaybeRunStdioCLI checks os.Args for the `proxy-stdio` subcommand and executes the bridge if requested.
func MaybeRunStdioCLI() (bool, error) {
	if len(os.Args) < 2 || os.Args[1] != "proxy-stdio" {
		return false, nil
	}
	fs := flag.NewFlagSet("proxy-stdio", flag.ExitOnError)
	endpoint := fs.String("endpoint", DefaultStdioEndpoint, "running GDG Streamable HTTP MCP endpoint")
	authTokenEnv := fs.String("auth-token-env", "", "optional environment variable holding GDG Bearer token")
	clientName := fs.String("client", "stdio", "client identifier forwarded in X-GDG-Client for audit attribution")
	_ = fs.Parse(os.Args[2:])

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return true, RunStdioProxy(ctx, os.Stdin, os.Stdout, os.Stderr, StdioProxyOptions{
		Endpoint:     *endpoint,
		AuthTokenEnv: *authTokenEnv,
		ClientName:   *clientName,
	})
}

// RunStdioProxy reads newline-delimited JSON-RPC messages from r, forwards them to the
// running GDG Streamable HTTP endpoint (without setting an Origin header), and writes
// JSON-RPC responses back to w. Diagnostics and daemon-unreachable hints go to errOut.
func RunStdioProxy(ctx context.Context, r io.Reader, w io.Writer, errOut io.Writer, opts StdioProxyOptions) error {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = DefaultStdioEndpoint
	}
	client := opts.HTTPClient
	if client == nil {
		// Allow long-running dev_exec / build commands (up to MaxTimeoutSec + margin).
		client = &http.Client{Timeout: 11 * time.Minute}
	}
	if errOut == nil {
		errOut = io.Discard
	}

	clientTag := security.SanitizeClientName(opts.ClientName)
	if clientTag == "" {
		clientTag = "stdio"
	}

	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		if ctx.Err() != nil {
			return nil
		}
		line, readErr := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			if err := forwardStdioRPC(ctx, client, endpoint, opts.AuthTokenEnv, clientTag, trimmed, w, errOut); err != nil {
				return err
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func forwardStdioRPC(ctx context.Context, client *http.Client, endpoint, authTokenEnv, clientTag string, payload []byte, w io.Writer, errOut io.Writer) error {
	var env rpcEnvelope
	_ = json.Unmarshal(payload, &env)
	hasID := len(bytes.TrimSpace(env.ID)) > 0 && !bytes.Equal(bytes.TrimSpace(env.ID), []byte("null"))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return writeStdioRPCError(w, errOut, env.ID, hasID, -32603, fmt.Sprintf("gdg proxy-stdio: build request failed: %v", err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set(security.ClientHeaderName, clientTag)
	// Explicitly do not set Origin so GDG HTTPGuard accepts this local non-browser client.
	if envName := strings.TrimSpace(authTokenEnv); envName != "" {
		if tok := os.Getenv(envName); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		msg := fmt.Sprintf("GDG daemon unreachable at %s (%v). Start Gemini Dev Gateway.app or run `gdg` first.", endpoint, err)
		return writeStdioRPCError(w, errOut, env.ID, hasID, -32000, msg)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return writeStdioRPCError(w, errOut, env.ID, hasID, -32000, fmt.Sprintf("gdg proxy-stdio: read response failed: %v", err))
	}

	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("GDG daemon returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		return writeStdioRPCError(w, errOut, env.ID, hasID, -32000, msg)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "text/event-stream") {
		return writeSSEPayloads(w, body)
	}

	trimmedBody := bytes.TrimSpace(body)
	if len(trimmedBody) == 0 {
		return nil
	}
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, trimmedBody); err == nil {
		compacted.WriteByte('\n')
		_, err = w.Write(compacted.Bytes())
		return err
	}
	trimmedBody = append(trimmedBody, '\n')
	_, err = w.Write(trimmedBody)
	return err
}

func writeSSEPayloads(w io.Writer, body []byte) error {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		if _, err := io.WriteString(w, data+"\n"); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func writeStdioRPCError(w io.Writer, errOut io.Writer, id json.RawMessage, hasID bool, code int, msg string) error {
	_, _ = fmt.Fprintf(errOut, "[gdg proxy-stdio] %s\n", msg)
	if !hasID {
		return nil
	}
	resp := rpcErrorResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: rpcErrorBody{
			Code:    code,
			Message: msg,
		},
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = w.Write(raw)
	return err
}
