package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/AviramPiletzki/ai-assistant/internal/agent"
	"github.com/AviramPiletzki/ai-assistant/internal/conversation"
	"github.com/AviramPiletzki/ai-assistant/internal/platform/sqlite"
)

const (
	defaultMemoryURL  = "http://localhost:8082"
	defaultSearchURL  = "http://localhost:8081"
	defaultToolsvcURL = "http://localhost:8083"
	maxConcurrent     = 20 // max parallel Anthropic requests
)

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// userMutex serialises Load→Run→Save for each individual user so that two
// rapid messages from the same user cannot race on their conversation history.
type userMutex struct {
	mu sync.Mutex
	m  map[int64]*sync.Mutex
}

func newUserMutex() *userMutex { return &userMutex{m: make(map[int64]*sync.Mutex)} }

func (u *userMutex) lock(id int64) func() {
	u.mu.Lock()
	if _, ok := u.m[id]; !ok {
		u.m[id] = &sync.Mutex{}
	}
	mu := u.m[id]
	u.mu.Unlock()

	mu.Lock()
	return mu.Unlock
}

func main() {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN is required")
	}

	dbPath := envOrDefault("GO_MEMORY_DB_PATH", "data/assistant.db")
	if err := os.MkdirAll(fmt.Sprintf("%s/..", dbPath), 0o755); err != nil {
		log.Printf("warn: could not create db directory: %v", err)
	}

	db, err := sqlite.Open(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	convStore := conversation.NewStore(db)

	dispatcher := agent.NewHTTPDispatcher(
		envOrDefault("GO_MEMORY_URL", defaultMemoryURL),
		envOrDefault("GO_SEARCH_URL", defaultSearchURL),
		envOrDefault("GO_TOOLSVC_URL", defaultToolsvcURL),
	)

	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	runner := agent.New(apiKey, agent.ToolDefinitions(), agent.BuildSystemPrompt, dispatcher)

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("telegram bot init: %v", err)
	}
	log.Printf("agentsvc running as @%s", bot.Self.UserName)

	sem := make(chan struct{}, maxConcurrent) // concurrency limiter
	users := newUserMutex()

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil || update.Message.From == nil {
			continue
		}
		update := update // capture for goroutine
		sem <- struct{}{}
		go func() {
			defer func() { <-sem }()
			handleUpdate(bot, convStore, runner, users, update)
		}()
	}
}

func handleUpdate(
	bot *tgbotapi.BotAPI,
	convStore *conversation.Store,
	runner *agent.Runner,
	users *userMutex,
	update tgbotapi.Update,
) {
	msg := update.Message
	userID := int64(msg.From.ID)
	chatID := msg.Chat.ID

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch {
	case msg.IsCommand():
		handleCommand(ctx, bot, convStore, runner, users, msg, userID, chatID)
	default:
		handleMessage(ctx, bot, convStore, runner, users, msg.Text, userID, chatID)
	}
}

func handleCommand(
	ctx context.Context,
	bot *tgbotapi.BotAPI,
	convStore *conversation.Store,
	runner *agent.Runner,
	users *userMutex,
	msg *tgbotapi.Message,
	userID, chatID int64,
) {
	switch msg.Command() {
	case "start":
		reply(bot, chatID, helpText())

	case "help":
		reply(bot, chatID, helpText())

	case "clear":
		unlock := users.lock(userID)
		err := convStore.Clear(ctx, userID)
		unlock()
		if err != nil {
			log.Printf("clear history for %d: %v", userID, err)
			reply(bot, chatID, "Could not clear conversation. Try again.")
			return
		}
		reply(bot, chatID, "Conversation cleared. Fresh start!")

	case "embyil":
		handleEmbyil(ctx, bot, chatID, envOrDefault("GO_TOOLSVC_URL", defaultToolsvcURL))

	case "counter":
		handleCounter(ctx, bot, chatID, envOrDefault("GO_TOOLSVC_URL", defaultToolsvcURL))

	case "brief":
		handleMessage(ctx, bot, convStore, runner, users,
			"Give me a morning briefing. Check: "+
				"(1) my upcoming events for today and tomorrow, "+
				"(2) my open tasks, "+
				"(3) how many unread emails I have. Keep it concise.",
			userID, chatID,
		)

	default:
		reply(bot, chatID, fmt.Sprintf("Unknown command /%s. Use /help.", msg.Command()))
	}
}

func handleMessage(
	ctx context.Context,
	bot *tgbotapi.BotAPI,
	convStore *conversation.Store,
	runner *agent.Runner,
	users *userMutex,
	text string,
	userID, chatID int64,
) {
	action := tgbotapi.NewChatAction(chatID, tgbotapi.ChatTyping)
	_, _ = bot.Send(action)

	// Serialise per-user: Load → Run → Save as a single atomic sequence.
	unlock := users.lock(userID)
	defer unlock()

	history, err := convStore.Load(ctx, userID)
	if err != nil {
		log.Printf("load history %d: %v", userID, err)
	}

	userContent, _ := json.Marshal(text)
	history = append(history, conversation.Message{Role: "user", Content: userContent})

	responseText, updated, err := runner.Run(ctx, userID, history)
	if err != nil {
		log.Printf("agent run for %d: %v", userID, err)
		reply(bot, chatID, userFacingError(err))
		return
	}

	if err := convStore.Save(ctx, userID, updated); err != nil {
		log.Printf("save history %d: %v", userID, err)
	}

	if responseText == "" {
		responseText = "Done."
	}
	reply(bot, chatID, responseText)
}

func reply(bot *tgbotapi.BotAPI, chatID int64, text string) {
	m := tgbotapi.NewMessage(chatID, text)
	m.ParseMode = "Markdown"
	if _, err := bot.Send(m); err != nil {
		m.ParseMode = ""
		_, _ = bot.Send(m)
	}
}

func userFacingError(err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "credit balance") || strings.Contains(msg, "billing"):
		return "API credits exhausted. Please top up at console.anthropic.com."
	case strings.Contains(msg, "authentication") || strings.Contains(msg, "invalid api key"):
		return "API key issue. Please check your configuration."
	case strings.Contains(msg, "rate limit") || strings.Contains(msg, "overloaded"):
		return "The AI is overloaded right now. Please try again in a moment."
	default:
		return "Something went wrong. Please try again."
	}
}

// embyilResult is used to unmarshal the toolsvc /v1/embyil/run response.
type embyilResult struct {
	Status   string `json:"status"`
	N        int    `json:"n"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
	Error    string `json:"error"`
}

// counterResult is used to unmarshal the toolsvc /v1/embyil/counter response.
type counterResult struct {
	N        int    `json:"n"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
	Error    string `json:"error"`
}

// handleEmbyil runs the EmbyIL trial signup via toolsvc and reports the result.
// Uses the parent ctx (5-min deadline) — no extra client timeout needed.
func handleEmbyil(ctx context.Context, bot *tgbotapi.BotAPI, chatID int64, toolsvcURL string) {
	reply(bot, chatID, "Starting trial signup... this may take up to 3 minutes.")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, toolsvcURL+"/v1/embyil/run", http.NoBody)
	if err != nil {
		reply(bot, chatID, "Failed to start signup: "+err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		reply(bot, chatID, "Signup request failed: "+err.Error())
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result embyilResult
	if err := json.Unmarshal(body, &result); err != nil {
		reply(bot, chatID, "Could not parse signup result.")
		return
	}

	if result.Status == "success" {
		reply(bot, chatID, fmt.Sprintf(
			"✅ *REGISTRATION SUCCEEDED*\n\nEmail: `%s`\nUsername: `%s`\nPassword: `%s`\nNext N: %d",
			result.Email, result.Username, result.Password, result.N+1,
		))
	} else {
		reply(bot, chatID, fmt.Sprintf(
			"❌ *REGISTRATION FAILED*\n\nEmail: `%s`\nError: %s",
			result.Email, result.Error,
		))
	}
}

// handleCounter shows the current trial counter and next test credentials.
func handleCounter(ctx context.Context, bot *tgbotapi.BotAPI, chatID int64, toolsvcURL string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, toolsvcURL+"/v1/embyil/counter", http.NoBody)
	if err != nil {
		reply(bot, chatID, "Counter request failed: "+err.Error())
		return
	}

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		reply(bot, chatID, "Counter request failed: "+err.Error())
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result counterResult
	if err := json.Unmarshal(body, &result); err != nil {
		reply(bot, chatID, "Could not parse counter result.")
		return
	}

	if result.Error != "" {
		reply(bot, chatID, "Counter error: "+result.Error)
		return
	}
	reply(bot, chatID, fmt.Sprintf(
		"📊 *Counter Status*\n\nCurrent N: `%d`\nNext N: `%d`\n\n*Current Test Credentials:*\nEmail: `%s`\nUsername: `%s`\nPassword: `%s`\n\nRun /embyil to execute registration.",
		result.N, result.N+1, result.Email, result.Username, result.Password,
	))
}

func helpText() string {
	return "Just chat with me naturally! I can:\n" +
		"- Answer questions and search the web\n" +
		"- Remember things you tell me\n" +
		"- Manage your Google Calendar\n" +
		"- Read and send Gmail\n" +
		"- Manage Google Tasks\n" +
		"- Run EmbyIL trial signup automation\n\n" +
		"Commands:\n" +
		"/brief   — morning briefing (calendar + tasks + email)\n" +
		"/embyil  — run EmbyIL trial signup automation\n" +
		"/counter — check current counter and test credentials\n" +
		"/clear   — start a fresh conversation\n" +
		"/help    — show this message"
}
