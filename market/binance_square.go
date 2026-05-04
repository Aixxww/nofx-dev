package market

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"nofx/logger"
	"nofx/store"
)

const (
	sqFeedUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36"
	sqContentType   = "application/json"

	likeWeight    = 1
	commentWeight = 3
	shareWeight   = 5

	decayHalfLifeHours = 0.25 // 15 minutes
	decayMinEffective  = 0.005

	maxAuthorsPerToken = 2
	authorExtraWeight  = 0.25
	similarTextWeight  = 0.35

	minLikes    = 3
	minComments = 2
	defaultTopN = 20
	windowHours = 0.25 // 15 minutes
)

var textSignatureCleaner = regexp.MustCompile(`https?://\S+`)
var extractedTokenPattern = regexp.MustCompile(`[#\$]([A-Z]{2,10})\b`)

var excludedSymbols = map[string]struct{}{
	"BTC": {}, "ETH": {}, "NEAR": {}, "SOL": {}, "AVAX": {},
	"MATIC": {}, "AAVE": {}, "DOT": {}, "LINK": {}, "UNI": {},
	"ADA": {}, "XRP": {}, "SUI": {}, "APT": {}, "SEI": {},
	"ARB": {}, "OP": {}, "USDT": {}, "USDC": {}, "BUSD": {},
	"DAI": {}, "USDE": {}, "TUSD": {}, "FDUSD": {}, "PYUSD": {},
	"OCEAN": {}, "RNDR": {}, "FET": {}, "AI": {}, "GM": {},
	"GT": {}, "OKB": {}, "BNB": {}, "HT": {}, "MX": {},
}

var botNamePattern = regexp.MustCompile(`(?i)^(binance|user|binancian|anonymous)+[-]?[a-z0-9]{3,}$`)

type BinanceSquareProvider struct {
	store   *store.SocialStore
	http    *http.Client
	ticker  *time.Ticker
	closeCh chan struct{}
}

func NewSocialHeatProvider(s *store.SocialStore, pollSeconds int) *BinanceSquareProvider {
	if pollSeconds < 30 {
		pollSeconds = 300
	}
	return &BinanceSquareProvider{
		store:   s,
		http:    &http.Client{Timeout: 15 * time.Second},
		ticker:  time.NewTicker(time.Duration(pollSeconds) * time.Second),
		closeCh: make(chan struct{}),
	}
}

func (p *BinanceSquareProvider) Name() string { return "binance_square" }

func (p *BinanceSquareProvider) Start() {
	logger.Info("📊 BinanceSquare social heat provider started")
	go p.pollLoop()
}

func (p *BinanceSquareProvider) Stop() {
	p.ticker.Stop()
	close(p.closeCh)
	logger.Info("📊 BinanceSquare social heat provider stopped")
}

func (p *BinanceSquareProvider) pollLoop() {
	p.fetchAndProcess()
	for {
		select {
		case <-p.ticker.C:
			p.fetchAndProcess()
		case <-p.closeCh:
			return
		}
	}
}

func (p *BinanceSquareProvider) fetchAndProcess() {
	ctx := time.Now()
	posts, err := p.fetchFeed()
	if err != nil {
		logger.Infof("⚠️  Square heat fetch error: %v", err)
		return
	}
	if len(posts) == 0 {
		return
	}

	if err := p.store.UpsertPosts(posts); err != nil {
		logger.Infof("⚠️  Square heat persist posts: %v", err)
	}

	heatData := p.computeHeatScores(posts, ctx)
	if len(heatData) == 0 {
		return
	}

	var scores []*store.SquareHeatScore
	for _, hd := range heatData {
		scores = append(scores, &store.SquareHeatScore{
			Symbol:        hd.Symbol,
			HeatScore:     hd.HeatScore,
			Mentions:      hd.Mentions,
			UniquePosts:   hd.UniquePosts,
			UniqueAuthors: hd.UniqueAuthors,
			TotalLikes:    hd.TotalLikes,
			TotalComments: hd.TotalComments,
			TotalShares:   hd.TotalShares,
			Trend:         hd.Trend,
			TrendPct:      hd.TrendPctChange,
			RecordedAt:    time.Now(),
		})
	}

	if err := p.store.SaveHeatScores(scores); err != nil {
		logger.Infof("⚠️  Square heat persist scores: %v", err)
	}

	p.cacheHeatData(heatData)
	elapsed := time.Since(ctx)
	logger.Infof("✅ Square heat: %d posts → %d tokens scored (%.1fs)",
		len(posts), len(heatData), elapsed.Seconds())
}

type cachedHeatEntry struct {
	heatData *SocialHeatData
	seen     time.Time
}

var (
	heatCacheMu sync.RWMutex
	heatCache   = map[string]*cachedHeatEntry{}
)

func (p *BinanceSquareProvider) cacheHeatData(hd map[string]*SocialHeatData) {
	heatCacheMu.Lock()
	defer heatCacheMu.Unlock()
	for k, v := range hd {
		heatCache[k] = &cachedHeatEntry{heatData: v, seen: time.Now()}
	}
}

func (p *BinanceSquareProvider) GetSocialHeat(windowMinutes, limit int) ([]SocialHeatEntry, error) {
	heatCacheMu.RLock()
	defer heatCacheMu.RUnlock()

	var entries []SocialHeatEntry
	for _, ce := range heatCache {
		if ce.heatData == nil {
			continue
		}
		hd := ce.heatData
		entries = append(entries, SocialHeatEntry{
			Symbol:         hd.Symbol,
			HeatScore:      hd.HeatScore,
			Trend:          hd.Trend,
			TrendPctChange: hd.TrendPctChange,
		})
	}

	for i := 0; i < len(entries)-1; i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].HeatScore > entries[i].HeatScore {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	if limit > 0 && limit < len(entries) {
		entries = entries[:limit]
	}
	return entries, nil
}

func (p *BinanceSquareProvider) GetTokenHeat(symbol string) (*SocialHeatData, error) {
	symbol = strings.ToUpper(symbol)
	heatCacheMu.RLock()
	ce, ok := heatCache[symbol]
	heatCacheMu.RUnlock()
	if !ok || ce == nil || ce.heatData == nil {
		return nil, nil
	}
	return ce.heatData, nil
}

type rawFeedPost struct {
	PostID     string
	UserID     string
	AuthorName string
	Content    string
	Likes      int
	Comments   int
	Shares     int
	PostedAt   time.Time
	Tokens     []string
}

func (p *BinanceSquareProvider) fetchFeed() ([]*store.SquarePost, error) {
	methods := []func() ([]rawFeedPost, error){
		p.fetchPublicFeed,
		p.fetchCMSFeed,
	}

	for _, fetch := range methods {
		posts, err := fetch()
		if err == nil && len(posts) > 0 {
			return p.convertToStorePosts(posts), nil
		}
		if err != nil {
			logger.Debugf("Square feed attempt: %v", err)
		}
	}
	return nil, nil
}

func (p *BinanceSquareProvider) fetchPublicFeed() ([]rawFeedPost, error) {
	var allPosts []rawFeedPost

	for page := 1; page <= 3; page++ {
		url := fmt.Sprintf(
			"https://www.binance.com/bapi/composite/v1/public/cms/article/list/query?"+
				"catalogId=76&pageNo=%d&pageSize=50&strategy=2&lang=en",
			page,
		)

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", sqFeedUserAgent)

		resp, err := p.http.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()

		if resp.StatusCode != 200 {
			continue
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			continue
		}

		var root struct {
			Code string `json:"code"`
			Data struct {
				List []struct {
					ID             string `json:"id"`
					Title          string `json:"title"`
					Content        string `json:"content"`
					ThumbnailURL   string `json:"thumbnailUrl"`
					LikeCount      int    `json:"likeCount"`
					CommentCount   int    `json:"commentCount"`
					ShareCount     int    `json:"shareCount"`
					PostTime       int64  `json:"postTime"`
					CreateTime     int64  `json:"createTime"`
					CoinsTag       string `json:"coinsTag"`
					TradingPairs   string `json:"tradingPairs"`
					AuthorName     string `json:"authorName"`
					AuthorID       string `json:"authorId"`
					QuoteCount     int    `json:"quoteCount"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &root); err != nil {
			continue
		}
		if root.Code != "000000" {
			continue
		}

		for _, item := range root.Data.List {
			tokens := extractTokensFromPairs(item.TradingPairs)
			tokens = append(tokens, extractTokensFromPairs(item.CoinsTag)...)
			tokens = append(tokens, p.extractTokensFromText(item.Title+" "+item.Content)...)

			seen := map[string]struct{}{}
			var unique []string
			for _, t := range tokens {
				if strings.ToUpper(t) == t {
					if _, ok := excludedSymbols[t]; !ok {
						if _, dup := seen[t]; !dup {
							seen[t] = struct{}{}
							unique = append(unique, t)
						}
					}
				}
			}

			if !passesQualityFilter(item.LikeCount, item.CommentCount, item.AuthorName, item.AuthorID) {
				continue
			}

			ts := time.Unix(item.PostTime/1000, 0)
			if item.PostTime < 1e11 {
				ts = time.Unix(item.PostTime, 0)
			}
			if time.Since(ts) > 24*time.Hour {
				continue
			}

			allPosts = append(allPosts, rawFeedPost{
				PostID:     item.ID,
				UserID:     item.AuthorID,
				AuthorName: item.AuthorName,
				Content:    item.Title + "\n" + item.Content,
				Likes:      item.LikeCount,
				Comments:   item.CommentCount,
				Shares:     item.QuoteCount,
				PostedAt:   ts,
				Tokens:     unique,
			})
		}
	}

	return allPosts, nil
}

func (p *BinanceSquareProvider) fetchCMSFeed() ([]rawFeedPost, error) {
	url := "https://www.binance.com/bapi/composite/v1/public/cms/article/list/query?catalogId=76&pageNo=1&pageSize=30&strategy=2&lang=en"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", sqFeedUserAgent)

	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var root struct {
		Code string `json:"code"`
		Data struct {
			List []struct {
				ID             string `json:"id"`
				Title          string `json:"title"`
				Content        string `json:"content"`
				ThumbnailURL   string `json:"thumbnailUrl"`
				LikeCount      int    `json:"likeCount"`
				CommentCount   int    `json:"commentCount"`
				ShareCount     int    `json:"shareCount"`
				PostTime       int64  `json:"postTime"`
				CreateTime     int64  `json:"createTime"`
				CoinsTag       string `json:"coinsTag"`
				TradingPairs   string `json:"tradingPairs"`
				AuthorName     string `json:"authorName"`
				AuthorID       string `json:"authorId"`
				QuoteCount     int    `json:"quoteCount"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	if root.Code != "000000" {
		return nil, fmt.Errorf("api code %s", root.Code)
	}

	var posts []rawFeedPost
	for _, item := range root.Data.List {
		tokens := extractTokensFromPairs(item.TradingPairs)
		tokens = append(tokens, extractTokensFromPairs(item.CoinsTag)...)
		tokens = append(tokens, p.extractTokensFromText(item.Title+" "+item.Content)...)

		seen := map[string]struct{}{}
		var unique []string
		for _, t := range tokens {
			upper := strings.ToUpper(t)
			if upper != t {
				continue
			}
			if _, ok := excludedSymbols[upper]; ok {
				continue
			}
			if _, dup := seen[upper]; !dup {
				seen[upper] = struct{}{}
				unique = append(unique, upper)
			}
		}

		if !passesQualityFilter(item.LikeCount, item.CommentCount, item.AuthorName, item.AuthorID) {
			continue
		}

		ts := time.Unix(item.PostTime/1000, 0)
		if item.PostTime < 1e11 {
			ts = time.Unix(item.PostTime, 0)
		}
		if time.Since(ts) > 24*time.Hour {
			continue
		}

		posts = append(posts, rawFeedPost{
			PostID:     item.ID,
			UserID:     item.AuthorID,
			AuthorName: item.AuthorName,
			Content:    item.Title + "\n" + item.Content,
			Likes:      item.LikeCount,
			Comments:   item.CommentCount,
			Shares:     item.QuoteCount,
			PostedAt:   ts,
			Tokens:     unique,
		})
	}

	return posts, nil
}

func (p *BinanceSquareProvider) convertToStorePosts(posts []rawFeedPost) []*store.SquarePost {
	var result []*store.SquarePost
	for _, rp := range posts {
		tokensBytes, _ := json.Marshal(rp.Tokens)
		result = append(result, &store.SquarePost{
			PostID:     rp.PostID,
			UserID:     rp.UserID,
			AuthorName: rp.AuthorName,
			Content:    rp.Content,
			Likes:      rp.Likes,
			Comments:   rp.Comments,
			Shares:     rp.Shares,
			PostedAt:   rp.PostedAt,
			TokensJSON: string(tokensBytes),
			FirstSeen:  time.Now(),
		})
	}
	return result
}

func extractTokensFromPairs(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	s = strings.ReplaceAll(s, "'", "")
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, " ", "")

	var tokens []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			tokens = append(tokens, strings.ToUpper(part))
		}
	}
	return tokens
}

func (p *BinanceSquareProvider) extractTokensFromText(text string) []string {
	upper := strings.ToUpper(text)
	matches := extractedTokenPattern.FindAllStringSubmatch(upper, -1)
	var tokens []string
	seen := map[string]struct{}{}
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		t := m[1]
		if _, ok := excludedSymbols[t]; !ok {
			if _, dup := seen[t]; !dup {
				seen[t] = struct{}{}
				tokens = append(tokens, t)
			}
		}
	}
	return tokens
}

func passesQualityFilter(likes, comments int, authorName, authorID string) bool {
	if likes >= minLikes || comments >= minComments {
		return true
	}
	if authorName == "" {
		return false
	}
	return !isDefaultBotName(authorName, authorID)
}

func isDefaultBotName(name, authorID string) bool {
	if name == "" {
		return true
	}
	if botNamePattern.MatchString(name) {
		return true
	}
	if len(name) >= 20 {
		allHexOrDigit := true
		for _, c := range name {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				allHexOrDigit = false
				break
			}
		}
		if allHexOrDigit {
			return true
		}
	}
	return false
}

func (p *BinanceSquareProvider) computeHeatScores(
	posts []*store.SquarePost,
	now time.Time,
) map[string]*SocialHeatData {
	tokenBuckets := map[string]*struct {
		score        float64
		mentions     int
		posts        int
		authors      int
		totalLikes   int
		totalComments int
		totalShares  int
	}{}

	authorCounts := map[string]int{}
	textSignatures := map[string]map[string]struct{}{}

	for _, post := range posts {
		var tokens []string
		if post.TokensJSON != "" {
			_ = json.Unmarshal([]byte(post.TokensJSON), &tokens)
		}
		if len(tokens) == 0 {
			continue
		}

		inc := likeWeight*post.Likes + commentWeight*post.Comments + shareWeight*post.Shares
		textSig := textSignatureOf(post.Content)
		elapsedHours := math.Max(0, now.Sub(post.PostedAt).Hours())
		decay := math.Pow(0.5, elapsedHours/decayHalfLifeHours)
		if decay < decayMinEffective {
			decay = decayMinEffective
		}

		rawPostScore := float64(inc) * decay
		authorKey := post.UserID

		for _, token := range tokens {
			key := authorKey + ":" + token
			authorCounts[key]++
			nAuthor := authorCounts[key]

			weight := 1.0
			if nAuthor > maxAuthorsPerToken {
				weight *= authorExtraWeight
			}

			if textSignatures[token] == nil {
				textSignatures[token] = map[string]struct{}{}
			}
			if textSig != "" {
				if _, dup := textSignatures[token][textSig]; dup {
					weight *= similarTextWeight
				} else {
					textSignatures[token][textSig] = struct{}{}
				}
			}

			if tokenBuckets[token] == nil {
				tokenBuckets[token] = &struct {
					score        float64
					mentions     int
					posts        int
					authors      int
					totalLikes   int
					totalComments int
					totalShares  int
				}{}
			}
			b := tokenBuckets[token]
			b.score += rawPostScore * weight
			b.mentions++
			if nAuthor == 1 {
				b.posts++
			}
			b.authors++
			b.totalLikes += post.Likes
			b.totalComments += post.Comments
			b.totalShares += post.Shares
		}
	}

	result := map[string]*SocialHeatData{}
	seenAuthors := map[string]map[string]bool{}

	for _, post := range posts {
		var tokens []string
		if post.TokensJSON != "" {
			_ = json.Unmarshal([]byte(post.TokensJSON), &tokens)
		}
		for _, token := range tokens {
			if seenAuthors[token] == nil {
				seenAuthors[token] = map[string]bool{}
			}
			seenAuthors[token][post.UserID] = true
		}
	}

	for token, bucket := range tokenBuckets {
		avgScore := bucket.score / math.Max(1, float64(bucket.mentions))
		hd := &SocialHeatData{
			Symbol:        token,
			HeatScore:     avgScore,
			Mentions:      bucket.mentions,
			UniquePosts:   bucket.posts,
			UniqueAuthors: len(seenAuthors[token]),
			TotalLikes:    bucket.totalLikes,
			TotalComments: bucket.totalComments,
			TotalShares:   bucket.totalShares,
			Trend:         "🆕",
			TrendPctChange: 0,
			WindowEnd:     now,
		}
		result[token] = hd
	}

	p.enrichTrend(result, time.Now(), 5*time.Minute)

	return result
}

func (p *BinanceSquareProvider) enrichTrend(
	current map[string]*SocialHeatData,
	_ time.Time,
	_ time.Duration,
) {
	latestScores, err := p.store.GetLatestPerSymbol(1)
	if err != nil {
		return
	}
	prevScores := map[string]float64{}
	for _, score := range latestScores {
		prevScores[score.Symbol] = score.HeatScore
	}

	for token, hd := range current {
		if prev, ok := prevScores[token]; ok && prev > 0 {
			changePct := ((hd.HeatScore - prev) / prev) * 100
			hd.TrendPctChange = changePct
			hd.Trend = computeTrendSymbol(changePct)
		}
	}
}

func computeTrendSymbol(changePct float64) string {
	switch {
	case changePct >= 50:
		return "↑↑"
	case changePct >= 15:
		return "↑"
	case changePct <= -50:
		return "↓↓"
	case changePct <= -15:
		return "↓"
	default:
		return "—"
	}
}

func textSignatureOf(text string) string {
	if text == "" {
		return ""
	}
	text = textSignatureCleaner.ReplaceAllString(text, " ")
	words := strings.Fields(strings.ToLower(text))
	if len(words) > 40 {
		words = words[:40]
	}
	return strings.Join(words, " ")
}
