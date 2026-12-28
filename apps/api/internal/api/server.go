package api

import (
	"github.com/daily-market-brief/api/internal/analyst"
	"github.com/daily-market-brief/api/internal/db"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
)

type Server struct {
	db             *db.DB
	summariesPath  string
	configDir      string // if set, admin sources endpoints are enabled
	analyst        analyst.Analyzer
	app            *fiber.App
}

// New creates the API server. If a is nil, a stub analyst is used.
// configDir: if non-empty, enables GET/PATCH /api/admin/sources (path to config folder containing news_sources.json).
func New(database *db.DB, summariesPath string, a analyst.Analyzer, configDir string) *Server {
	if a == nil {
		a = analyst.NewStub()
	}
	app := fiber.New(fiber.Config{
		DisableStartupMessage: false,
		JSONEncoder:           nil,
	})
	app.Use(logger.New())
	app.Use(cors.New())
	s := &Server{
		db:            database,
		summariesPath: summariesPath,
		configDir:     configDir,
		analyst:       a,
		app:           app,
	}
	s.routes()
	return s
}

func (s *Server) Listen(addr string) error {
	return s.app.Listen(addr)
}

// App returns the Fiber app for use with adaptor (e.g. Vercel serverless).
func (s *Server) App() *fiber.App {
	return s.app
}

func (s *Server) routes() {
	s.app.Get("/", s.root)
	s.app.Get("/api/health", s.health)
	s.app.Get("/api/summaries", s.summariesRange)
	s.app.Get("/api/summaries/day/:day/download", s.downloadSummary)
	s.app.Get("/api/summaries/day/:day", s.summaryByDay)
	s.app.Get("/api/summaries/week/:week", s.summaryByWeek)
	s.app.Get("/api/summaries/month/:month", s.summaryByMonth)
	s.app.Get("/api/news/day/:day", s.newsByDay)

	// Investment analyst (10-step framework, JSON schema)
	s.app.Get("/api/analyst/prompt", s.analystPrompt)
	s.app.Post("/api/analyze", s.analyzeOne)
	s.app.Get("/api/analysis/day/:day", s.analysisByDay)

	// Investor agents (risky / conservative simulated portfolios + feedback coach)
	s.app.Get("/api/agents/portfolios", s.agentsPortfolios)
	s.app.Get("/api/agents/portfolios/:id", s.agentPortfolioByID)
	s.app.Get("/api/agents/benchmark", s.agentsBenchmark)
	s.app.Post("/api/agents/run-day", s.agentsRunDay)
	s.app.Post("/api/agents/feedback", s.agentsFeedback)
	s.app.Get("/api/agents/feedback", s.agentsFeedbackHistory)
	s.app.Post("/api/agents/feedback/:id/recommendation", s.feedbackRecommendationAction)

	// Month-by-month history of well-known funds
	s.app.Get("/api/funds", s.fundsHistory)

	// Admin: panel HTML + API
	s.app.Get("/admin", s.adminPage)
	s.app.Get("/api/admin/sources", s.adminSourcesGet)
	s.app.Patch("/api/admin/sources/:id/enabled", s.adminSourceSetEnabled)

	// 404: evita "Cannot GET /"
	s.app.Use(s.notFound)
}
