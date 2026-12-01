package cmd

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	rice "github.com/GeertJohan/go.rice"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"
)

var tokenCmd = &cobra.Command{
	Use:   "token",
	Short: "Retrieve token for authenticating",
	RunE: func(cmd *cobra.Command, args []string) error {
		return tokenCmdFunc(cmd, args)
	},
}

func tokenInit() {
	tokenCmd.PersistentFlags().StringP("app", "a", "", "Pick one of the predefined apps: 'selfservice-portal'")
	tokenCmd.PersistentFlags().StringP("tenant", "t", "", "If not using a predefined app, specify a tenant ID")
	tokenCmd.PersistentFlags().StringP("scope", "s", "", "If not using a predefined app, specify scopes, e,g. 'openid,profile'")
	tokenCmd.PersistentFlags().String("app-id", "", "If not using a predefined app, specify Azure app registration ID")
	tokenCmd.PersistentFlags().BoolP("pipe", "p", false, "Output token to stdout")
}

const defaultTenant = "73a99466-ad05-4221-9f90-e7142aa2f6c1"

func tokenCmdFunc(cmd *cobra.Command, args []string) error {
	options := initTokenOptions()

	appInput, _ := cmd.Flags().GetString("app")
	tenantInput, _ := cmd.Flags().GetString("tenant")
	scopeInput, _ := cmd.Flags().GetString("scope")
	appIdInput, _ := cmd.Flags().GetString("app-id")
	isPiped, err := cmd.Flags().GetBool("pipe")
	if err != nil {
		return err
	}

	if tenantInput == "" {
		tenantInput = defaultTenant
	}

	if val, ok := options[appInput]; ok {
		scopeInput = val.Scope
		appIdInput = val.AppId
	} else {
		if appInput != "" {
			return fmt.Errorf("--app value doesn't exist")
		}
	}

	if appIdInput == "" || scopeInput == "" {
		return fmt.Errorf("missing configuration: make sure --app-id and --scope are specified if not using --app")
	}

	urlParsed, err := url.Parse(fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/authorize", tenantInput))
	if err != nil {
		return err
	}
	state, err := randomToken()
	if err != nil {
		return fmt.Errorf("generate OAuth state: %w", err)
	}
	nonce, err := randomToken()
	if err != nil {
		return fmt.Errorf("generate OAuth nonce: %w", err)
	}

	values := urlParsed.Query()
	values.Set("client_id", appIdInput)
	values.Set("response_type", "token")
	values.Set("scope", scopeInput)
	values.Set("nonce", nonce)
	values.Set("state", state)
	values.Set("redirect_uri", "http://localhost:4200/login")
	urlParsed.RawQuery = values.Encode()

	return responseServer(urlParsed.String(), state, isPiped)
}

func randomToken() (string, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(token[:]), nil
}

type tokenOptions struct {
	Scope string
	AppId string
}

func initTokenOptions() map[string]tokenOptions {
	options := make(map[string]tokenOptions)

	options["selfservice-portal"] = tokenOptions{
		Scope: "api://3007f683-c3c2-4bf9-b6bd-2af03fb94f6d/.default",
		AppId: "3007f683-c3c2-4bf9-b6bd-2af03fb94f6d",
	}

	return options
}

func responseServer(authURL, state string, isPiped bool) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:4200")
	if err != nil {
		return fmt.Errorf("listen for login callback: %w", err)
	}
	defer listener.Close()

	tokens := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", serveFile)
	mux.HandleFunc("/success", successHandler(state, tokens))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.Serve(listener) }()

	if err := browser.OpenURL(authURL); err != nil {
		server.Close()
		return fmt.Errorf("open browser: %w", err)
	}

	select {
	case token := <-tokens:
		time.Sleep(time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			return fmt.Errorf("shut down login server: %w", err)
		}
		if isPiped {
			fmt.Print(token)
		}
		return nil
	case err := <-serverErrors:
		return fmt.Errorf("serve login callback: %w", err)
	}
}

func successHandler(expectedState string, tokens chan<- string) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			http.Error(resp, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		req.Body = http.MaxBytesReader(resp, req.Body, 1<<20)
		if err := req.ParseForm(); err != nil {
			http.Error(resp, "invalid form", http.StatusBadRequest)
			return
		}
		if subtle.ConstantTimeCompare([]byte(req.PostForm.Get("state")), []byte(expectedState)) != 1 {
			http.Error(resp, "invalid state parameter", http.StatusBadRequest)
			return
		}
		token := req.PostForm.Get("token")
		if token == "" {
			http.Error(resp, "missing token", http.StatusBadRequest)
			return
		}

		box := rice.MustFindBox("token")
		templateData, err := box.HTTPBox().Bytes("success.html")
		if err != nil {
			log.Printf("read login success template: %v", err)
			http.Error(resp, "internal server error", http.StatusInternalServerError)
			return
		}
		templateParsed, err := template.New("gen").Parse(string(templateData))
		if err != nil {
			log.Printf("parse login success template: %v", err)
			http.Error(resp, "internal server error", http.StatusInternalServerError)
			return
		}
		var body bytes.Buffer
		if err := templateParsed.Execute(&body, templateVars{Token: token}); err != nil {
			log.Printf("render login success template: %v", err)
			http.Error(resp, "internal server error", http.StatusInternalServerError)
			return
		}
		resp.Header().Set("Content-Type", "text/html; charset=utf-8")
		resp.Header().Set("Cache-Control", "no-store")
		if _, err := resp.Write(body.Bytes()); err != nil {
			log.Printf("write login success response: %v", err)
			return
		}
		select {
		case tokens <- token:
		default:
		}
	}
}

func serveFile(resp http.ResponseWriter, req *http.Request) {
	box := rice.MustFindBox("token")
	httpBox := box.HTTPBox()
	path, _ := strings.CutPrefix(req.URL.Path, "/")

	var safePath string
	contentType := "text/html; charset=utf-8"
	switch path {
	case "login":
		safePath = "login.html"
	case "funcs.js":
		safePath = "funcs.js"
		contentType = "text/javascript; charset=utf-8"
	case "style.css":
		safePath = "style.css"
		contentType = "text/css; charset=utf-8"
	default:
		resp.WriteHeader(400)
		return
	}

	buf, err := httpBox.Bytes(safePath)
	if err != nil {
		resp.WriteHeader(400)
		return
	}

	resp.Header().Set("Content-Type", contentType)
	resp.WriteHeader(200)
	resp.Write(buf)
}

type templateVars struct {
	Token string
}
