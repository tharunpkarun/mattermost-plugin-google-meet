package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	pluginID        = "com.lifology.googlemeet"
	meetScope       = "https://www.googleapis.com/auth/meetings.space.created"
	meetSpacesURL   = "https://meet.googleapis.com/v2/spaces"
	kvEncKey        = "enc_key"
	kvTokenPrefix   = "token_"
	kvStatePrefix   = "oauth_state_"
	stateTTLSeconds = 600
)

var errNotConnected = errors.New("not connected to Google")

type configuration struct {
	GoogleClientID     string
	GoogleClientSecret string
	AccessType         string
}

type Plugin struct {
	plugin.MattermostPlugin

	configLock    sync.RWMutex
	configuration *configuration
}

func (p *Plugin) getConfiguration() *configuration {
	p.configLock.RLock()
	defer p.configLock.RUnlock()
	if p.configuration == nil {
		return &configuration{}
	}
	return p.configuration
}

func (p *Plugin) OnConfigurationChange() error {
	c := new(configuration)
	if err := p.API.LoadPluginConfiguration(c); err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	p.configLock.Lock()
	p.configuration = c
	p.configLock.Unlock()
	return nil
}

func (p *Plugin) OnActivate() error {
	if _, err := p.encryptionKey(); err != nil {
		return err
	}
	return p.API.RegisterCommand(&model.Command{
		Trigger:          "meet",
		DisplayName:      "Google Meet",
		Description:      "Start a Google Meet meeting in this channel",
		AutoComplete:     true,
		AutoCompleteDesc: "Start a Google Meet meeting. Also: connect, disconnect",
		AutoCompleteHint: "[start|connect|disconnect]",
	})
}

// ---------- configuration helpers ----------

func (p *Plugin) siteURL() string {
	cfg := p.API.GetConfig()
	if cfg == nil || cfg.ServiceSettings.SiteURL == nil {
		return ""
	}
	return strings.TrimRight(*cfg.ServiceSettings.SiteURL, "/")
}

func (p *Plugin) pluginURL() string { return p.siteURL() + "/plugins/" + pluginID }

func (p *Plugin) oauthConfig() (*oauth2.Config, error) {
	c := p.getConfiguration()
	if c.GoogleClientID == "" || c.GoogleClientSecret == "" {
		return nil, errors.New("the Google Meet plugin is not configured yet (missing Google OAuth client ID/secret); ask a system admin")
	}
	return &oauth2.Config{
		ClientID:     c.GoogleClientID,
		ClientSecret: c.GoogleClientSecret,
		Endpoint:     google.Endpoint,
		RedirectURL:  p.pluginURL() + "/oauth/complete",
		Scopes:       []string{meetScope},
	}, nil
}

// ---------- token storage (AES-GCM encrypted in the plugin KV store) ----------

func (p *Plugin) encryptionKey() ([]byte, error) {
	b, appErr := p.API.KVGet(kvEncKey)
	if appErr != nil {
		return nil, appErr
	}
	if len(b) == 32 {
		return b, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if appErr := p.API.KVSet(kvEncKey, key); appErr != nil {
		return nil, appErr
	}
	return key, nil
}

func (p *Plugin) saveToken(userID string, tok *oauth2.Token) error {
	key, err := p.encryptionKey()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	if appErr := p.API.KVSet(kvTokenPrefix+userID, sealed); appErr != nil {
		return appErr
	}
	return nil
}

func (p *Plugin) loadToken(userID string) (*oauth2.Token, error) {
	sealed, appErr := p.API.KVGet(kvTokenPrefix + userID)
	if appErr != nil {
		return nil, appErr
	}
	if len(sealed) == 0 {
		return nil, errNotConnected
	}
	key, err := p.encryptionKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errNotConnected
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
	if err != nil {
		return nil, errNotConnected
	}
	tok := new(oauth2.Token)
	if err := json.Unmarshal(plain, tok); err != nil {
		return nil, errNotConnected
	}
	return tok, nil
}

func (p *Plugin) deleteToken(userID string) {
	_ = p.API.KVDelete(kvTokenPrefix + userID)
}

// ---------- Google Meet ----------

type meetSpace struct {
	Name        string `json:"name"`
	MeetingURI  string `json:"meetingUri"`
	MeetingCode string `json:"meetingCode"`
}

func (p *Plugin) createSpace(userID string) (*meetSpace, error) {
	conf, err := p.oauthConfig()
	if err != nil {
		return nil, err
	}
	tok, err := p.loadToken(userID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	src := conf.TokenSource(ctx, tok)
	fresh, err := src.Token()
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) {
			// Refresh token revoked or expired: make the user reconnect.
			p.deleteToken(userID)
			return nil, errNotConnected
		}
		return nil, fmt.Errorf("refresh Google token: %w", err)
	}
	if fresh.AccessToken != tok.AccessToken {
		if fresh.RefreshToken == "" {
			fresh.RefreshToken = tok.RefreshToken
		}
		if err := p.saveToken(userID, fresh); err != nil {
			p.API.LogWarn("could not save refreshed token", "error", err.Error())
		}
	}
	client := oauth2.NewClient(ctx, oauth2.StaticTokenSource(fresh))

	access := p.getConfiguration().AccessType
	if access == "" {
		access = "OPEN"
	}
	space, status, err := postSpace(client, map[string]any{"config": map[string]any{"accessType": access}})
	if err != nil && status == http.StatusBadRequest {
		// The Workspace may not allow this access type; fall back to the account default.
		p.API.LogWarn("Meet rejected accessType, retrying with defaults", "accessType", access, "error", err.Error())
		space, status, err = postSpace(client, map[string]any{})
	}
	if err != nil {
		if status == http.StatusUnauthorized {
			p.deleteToken(userID)
			return nil, errNotConnected
		}
		return nil, err
	}
	return space, nil
}

func postSpace(client *http.Client, body map[string]any) (*meetSpace, int, error) {
	b, _ := json.Marshal(body)
	resp, err := client.Post(meetSpacesURL, "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, 0, fmt.Errorf("call Google Meet API: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("google Meet API returned %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	s := new(meetSpace)
	if err := json.Unmarshal(data, s); err != nil || s.MeetingURI == "" {
		return nil, resp.StatusCode, fmt.Errorf("unexpected Google Meet API response: %s", string(data))
	}
	return s, resp.StatusCode, nil
}

// startMeeting creates a space and posts the link in the channel as the user.
func (p *Plugin) startMeeting(userID, channelID, rootID string) (*model.Post, error) {
	if _, appErr := p.API.GetChannelMember(channelID, userID); appErr != nil {
		return nil, errors.New("you are not a member of this channel")
	}
	space, err := p.createSpace(userID)
	if err != nil {
		return nil, err
	}
	post := &model.Post{
		UserId:    userID,
		ChannelId: channelID,
		RootId:    rootID,
		Message:   fmt.Sprintf("I have started a Google Meet meeting: %s", space.MeetingURI),
	}
	post.AddProp("meeting_link", space.MeetingURI)
	post.AddProp("meeting_code", space.MeetingCode)
	post.AddProp("from_google_meet_plugin", true)
	created, appErr := p.API.CreatePost(post)
	if appErr != nil {
		return nil, appErr
	}
	return created, nil
}

// ---------- slash command ----------

func (p *Plugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	fields := strings.Fields(args.Command)
	action := "start"
	if len(fields) > 1 {
		action = strings.ToLower(fields[1])
	}
	reply := func(text string) (*model.CommandResponse, *model.AppError) {
		return &model.CommandResponse{ResponseType: model.CommandResponseTypeEphemeral, Text: text}, nil
	}
	connectURL := p.pluginURL() + "/oauth/connect"

	switch action {
	case "connect":
		return reply(fmt.Sprintf("[Click here to connect your Google account](%s). You only need to do this once.", connectURL))
	case "disconnect":
		p.deleteToken(args.UserId)
		return reply("Your Google account is disconnected from Mattermost. You can also remove access at https://myaccount.google.com/permissions")
	case "start", "":
		_, err := p.startMeeting(args.UserId, args.ChannelId, args.RootId)
		if errors.Is(err, errNotConnected) {
			return reply(fmt.Sprintf("Connect your Google account first: [connect Google](%s). Then run `/meet` again.", connectURL))
		}
		if err != nil {
			p.API.LogError("start meeting failed", "error", err.Error())
			return reply("Could not start a Google Meet meeting: " + err.Error())
		}
		return &model.CommandResponse{}, nil
	default:
		return reply("Usage: `/meet` to start a meeting, `/meet connect`, `/meet disconnect`.")
	}
}

// ---------- HTTP ----------

func (p *Plugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/oauth/connect":
		p.handleConnect(w, r)
	case "/oauth/complete":
		p.handleComplete(w, r)
	case "/api/v1/meetings":
		p.handleStartMeeting(w, r)
	case "/api/v1/status":
		p.handleStatus(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *Plugin) handleConnect(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	if userID == "" {
		http.Error(w, "Not logged in to Mattermost", http.StatusUnauthorized)
		return
	}
	conf, err := p.oauthConfig()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	sb := make([]byte, 24)
	if _, err := rand.Read(sb); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	state := hex.EncodeToString(sb)
	if appErr := p.API.KVSetWithExpiry(kvStatePrefix+state, []byte(userID), stateTTLSeconds); appErr != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	url := conf.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
	http.Redirect(w, r, url, http.StatusFound)
}

func (p *Plugin) handleComplete(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	if userID == "" {
		page(w, http.StatusUnauthorized, "Not logged in", "Log in to Mattermost in this browser and try again.")
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		page(w, http.StatusBadRequest, "Google sign-in was cancelled", "Error from Google: "+e)
		return
	}
	state := r.URL.Query().Get("state")
	stored, appErr := p.API.KVGet(kvStatePrefix + state)
	_ = p.API.KVDelete(kvStatePrefix + state)
	if appErr != nil || state == "" || string(stored) != userID {
		page(w, http.StatusBadRequest, "Link expired", "That sign-in link is invalid or expired. Start again from Mattermost.")
		return
	}
	conf, err := p.oauthConfig()
	if err != nil {
		page(w, http.StatusServiceUnavailable, "Not configured", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tok, err := conf.Exchange(ctx, r.URL.Query().Get("code"))
	if err != nil {
		p.API.LogError("oauth exchange failed", "error", err.Error())
		page(w, http.StatusBadGateway, "Could not connect", "Google did not accept the sign-in. Please try again.")
		return
	}
	if tok.RefreshToken == "" {
		if old, err := p.loadToken(userID); err == nil {
			tok.RefreshToken = old.RefreshToken
		}
	}
	if err := p.saveToken(userID, tok); err != nil {
		page(w, http.StatusInternalServerError, "Could not save", "Please try again.")
		return
	}
	page(w, http.StatusOK, "Google account connected", "You can close this tab and click the Google Meet button in Mattermost again.")
}

func (p *Plugin) handleStatus(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	_, err := p.loadToken(userID)
	writeJSON(w, http.StatusOK, map[string]any{"connected": err == nil, "connect_url": p.pluginURL() + "/oauth/connect"})
}

func (p *Plugin) handleStartMeeting(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ChannelID string `json:"channel_id"`
		RootID    string `json:"root_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || !model.IsValidId(req.ChannelID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid channel_id"})
		return
	}
	if req.RootID != "" && !model.IsValidId(req.RootID) {
		req.RootID = ""
	}
	post, err := p.startMeeting(userID, req.ChannelID, req.RootID)
	if errors.Is(err, errNotConnected) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "not_connected", "connect_url": p.pluginURL() + "/oauth/connect"})
		return
	}
	if err != nil {
		p.API.LogError("start meeting failed", "error", err.Error())
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"post_id": post.Id, "meeting_link": post.GetProp("meeting_link")})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func page(w http.ResponseWriter, status int, title, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem;color:#1f2328}h1{font-size:1.3rem}</style></head>
<body><h1>%s</h1><p>%s</p></body></html>`, html.EscapeString(title), html.EscapeString(title), html.EscapeString(msg))
}

func main() {
	plugin.ClientMain(&Plugin{})
}
