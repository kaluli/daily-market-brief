// dryrun plays both investor agents over stored news and real prices with one
// fictitious deposit in euros, and writes a report. It only reads from the
// database: the portfolios shown on the web are not touched.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/daily-market-brief/api/internal/agents"
	"github.com/daily-market-brief/api/internal/analyst"
	"github.com/daily-market-brief/api/internal/config"
	"github.com/daily-market-brief/api/internal/db"
	"github.com/daily-market-brief/api/internal/dryrun"
	"github.com/daily-market-brief/api/internal/news"
)

const (
	day              = 24 * time.Hour
	warmupDays       = 7   // news read before the first session, for the agents' windows
	maxPriceAgeDays  = 5   // long weekends included
	similarHeadlines = 0.6 // above this, two headlines tell the same story
)

func main() {
	today := time.Now().UTC().Format("2006-01-02")
	from := flag.String("from", time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02"), "primer día YYYY-MM-DD")
	to := flag.String("to", today, "último día YYYY-MM-DD")
	euros := flag.Float64("eur", 5000, "euros ficticios por agente")
	cost := flag.Float64("cost", 0.001, "comisión más spread por operación (0.001 = 0,1 %)")
	fx := flag.Float64("fx", 0, "dólares por euro si no hay EURUSD.csv")
	perDay := flag.Int("news", 15, "noticias por día que lee el modelo")
	pricesDir := flag.String("prices", "../../data/prices", "carpeta con los CSV de precios")
	outDir := flag.String("out", "../../tmp/dryrun", "carpeta de salida")
	export := flag.String("export", "", "solo escribir en este archivo las noticias a leer, sin simular")
	readings := flag.String("readings", "", "usar las lecturas de este archivo en vez de un modelo")
	reader := flag.String("reader", "externo", "quién hizo las lecturas de -readings, para el informe")
	flag.Parse()

	start, err := time.Parse("2006-01-02", *from)
	if err != nil {
		log.Fatalf("-from: %v", err)
	}
	end, err := time.Parse("2006-01-02", *to)
	if err != nil {
		log.Fatalf("-to: %v", err)
	}
	weights, err := config.LoadRankingWeights(config.FindConfigDir())
	if err != nil {
		log.Fatalf("ranking_weights.json: %v", err)
	}
	database, err := db.New(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()
	if *export != "" {
		if err := exportNews(database, weights, start, end, *perDay, *export); err != nil {
			log.Fatalf("exportar: %v", err)
		}
		return
	}
	prices, err := dryrun.LoadPrices(*pricesDir)
	if err != nil {
		log.Fatalf("precios: %v", err)
	}
	// Checked before the slow part: a stale file would silently cut the run short.
	oldest := end.AddDate(0, 0, -maxPriceAgeDays).Format("2006-01-02")
	for _, a := range agents.Universe {
		if last := prices.LastDay(a.Ticker); last < oldest {
			log.Fatalf("los precios de %s llegan hasta %q y pediste simular hasta %s: corré scripts/fetch-prices.sh", a.Ticker, last, *to)
		}
	}
	analyzer, provider := analyst.NewAnalyzerFromEnv()
	if *readings != "" {
		if analyzer, err = loadReadings(*readings); err != nil {
			log.Fatalf("lecturas: %v", err)
		}
		provider = *reader
	}
	if provider == "stub" {
		log.Fatal("no hay un modelo configurado: definí OLLAMA_BASE_URL u OPENAI_API_KEY")
	}
	if m := os.Getenv("OLLAMA_MODEL"); provider == "ollama" && m != "" {
		provider += " " + m
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	cache := &analysisCache{} // hand-made readings are already on disk
	if *readings == "" {
		if cache, err = openCache(filepath.Join(*outDir, "analisis.json")); err != nil {
			log.Fatalf("caché: %v", err)
		}
	}

	ctx := context.Background()
	coverage := dryrun.Coverage{Provider: provider}
	var evidence []dryrun.Evidence
	for d := start.Add(-warmupDays * day); !d.After(end); d = d.Add(day) {
		label := d.Format("2006-01-02")
		items, err := database.NewsItemsByDay(ctx, d)
		if err != nil {
			log.Fatalf("noticias de %s: %v", label, err)
		}
		coverage.Days++
		if len(items) == 0 {
			coverage.EmptyDays = append(coverage.EmptyDays, label)
			continue
		}
		items = pick(items, weights, *perDay)
		analyzed := 0
		for i, it := range items {
			res, err := cache.analyze(ctx, analyzer, provider, it)
			if err != nil {
				log.Printf("%s %d/%d falló: %v", label, i+1, len(items), err)
				continue
			}
			analyzed++
			if res.Relevance != analyst.RelevanceMarketMoving {
				continue
			}
			coverage.MarketMoves++
			evidence = append(evidence, evidenceFrom(label, it, res)...)
		}
		log.Printf("%s: %d de %d noticias analizadas", label, analyzed, len(items))
		if analyzed == 0 {
			log.Fatalf("%s: no se pudo analizar ninguna noticia, ¿está encendido el modelo? Lo ya analizado queda guardado.", label)
		}
		coverage.News += len(items)
		coverage.Analyzed += analyzed
	}

	result, err := dryrun.Run(dryrun.Config{From: *from, To: *to, Euros: *euros, CostRate: *cost, FixedFX: *fx}, prices, evidence)
	if err != nil {
		log.Fatal(err)
	}
	report := dryrun.Markdown(result, coverage)
	data, err := json.MarshalIndent(map[string]any{"result": result, "coverage": coverage, "evidence": evidence}, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	for name, content := range map[string][]byte{"informe.md": []byte(report), "resultado.json": data} {
		if err := os.WriteFile(filepath.Join(*outDir, name), content, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	os.Stdout.WriteString(report)
}

// pick ranks the day's news with the current keyword rules (stored scores may
// predate them), drops repeated stories and keeps the first n.
func pick(items []db.NewsItem, weights *config.RankingWeightsConfig, n int) []db.NewsItem {
	score := func(it db.NewsItem) float64 {
		w, ok := weights.SourceWeights[it.Source]
		if !ok {
			w = 1
		}
		return w * news.KeywordMultiplier(it.Title, weights)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if a, b := score(items[i]), score(items[j]); a != b {
			return a > b
		}
		return items[i].URL < items[j].URL
	})
	var out []db.NewsItem
	for _, it := range items {
		repeated := false
		for _, o := range out {
			if news.TitleSimilarity(o.Title, it.Title) >= similarHeadlines {
				repeated = true
				break
			}
		}
		if !repeated {
			out = append(out, it)
		}
		if len(out) == n {
			break
		}
	}
	return out
}

// evidenceFrom counts each news item once per ETF, however many of the assets
// it names map to that ETF. Assets that contradict each other cancel out.
func evidenceFrom(label string, it db.NewsItem, res *analyst.AnalysisResult) []dryrun.Evidence {
	sum := map[string]int{}
	for _, asset := range res.AffectedAssets {
		if ticker, dir := agents.Direction(asset, res.DirectionalBias); dir != 0 {
			sum[ticker] += dir
		}
	}
	var out []dryrun.Evidence
	for _, a := range agents.Universe {
		dir := 0
		switch s := sum[a.Ticker]; {
		case s > 0:
			dir = 1
		case s < 0:
			dir = -1
		default:
			continue
		}
		out = append(out, dryrun.Evidence{Day: label, Ticker: a.Ticker, Dir: dir, Title: it.Title, URL: it.URL})
	}
	return out
}

// analysisCache keeps every model answer on disk, so an interrupted run
// resumes and repeating a run gives the same result.
type analysisCache struct {
	path    string
	entries map[string]*analyst.AnalysisResult
}

func openCache(path string) (*analysisCache, error) {
	c := &analysisCache{path: path, entries: map[string]*analyst.AnalysisResult{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	return c, json.Unmarshal(b, &c.entries)
}

func (c *analysisCache) analyze(ctx context.Context, a analyst.Analyzer, provider string, it db.NewsItem) (*analyst.AnalysisResult, error) {
	key := provider + "|" + it.ID.String()
	if r := c.entries[key]; r != nil {
		return r, nil
	}
	r, err := a.Analyze(ctx, analyst.NewsInput{Title: it.Title, URL: it.URL, Source: it.Source, Summary: it.Description()})
	if err != nil {
		return nil, err
	}
	if c.path == "" {
		return r, nil
	}
	c.entries[key] = r
	b, err := json.Marshal(c.entries)
	if err != nil {
		return nil, err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return nil, err
	}
	return r, os.Rename(tmp, c.path)
}

// exportedNews is one item for an outside reader. It carries no prices, so
// whoever reads it cannot know how the market reacted.
type exportedNews struct {
	URL         string `json:"url"`
	Day         string `json:"day"`
	Source      string `json:"source"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

func exportNews(database *db.DB, weights *config.RankingWeightsConfig, start, end time.Time, perDay int, path string) error {
	out := []exportedNews{}
	for d := start.Add(-warmupDays * day); !d.After(end); d = d.Add(day) {
		items, err := database.NewsItemsByDay(context.Background(), d)
		if err != nil {
			return err
		}
		for _, it := range pick(items, weights, perDay) {
			out = append(out, exportedNews{it.URL, d.Format("2006-01-02"), it.Source, it.Title, it.Description()})
		}
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	log.Printf("%d noticias en %s", len(out), path)
	return os.WriteFile(path, b, 0o644)
}

// readingsAnalyzer answers from a file of url -> analysis.
type readingsAnalyzer map[string]*analyst.AnalysisResult

func loadReadings(path string) (readingsAnalyzer, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r readingsAnalyzer
	return r, json.Unmarshal(b, &r)
}

func (r readingsAnalyzer) Analyze(_ context.Context, in analyst.NewsInput) (*analyst.AnalysisResult, error) {
	if res := r[in.URL]; res != nil {
		return res, nil
	}
	return nil, errors.New("sin lectura")
}
