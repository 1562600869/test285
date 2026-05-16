package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
}

type Contest struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	IsPublic    bool      `json:"is_public"`
	ProblemList []int     `json:"problem_list"`
}

type Problem struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Difficulty  string    `json:"difficulty"`
	Score       int       `json:"score"`
	TestCases   []TestCase `json:"test_cases"`
}

type TestCase struct {
	ID       int    `json:"id,omitempty"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
}

type Submission struct {
	ID         int       `json:"id"`
	UserID     int       `json:"user_id"`
	Username   string    `json:"username,omitempty"`
	ProblemID  int       `json:"problem_id"`
	ContestID  int       `json:"contest_id"`
	Code       string    `json:"code"`
	Status     string    `json:"status"`
	Score      int       `json:"score"`
	RunTime    int       `json:"run_time"`
	Memory     int       `json:"memory"`
	SubmitTime time.Time `json:"submit_time"`
}

type RankItem struct {
	UserID       int       `json:"user_id"`
	Username     string    `json:"username"`
	TotalScore   int       `json:"total_score"`
	TotalTime    int       `json:"total_time"`
	LastACTime   time.Time `json:"last_ac_time"`
	ProblemStats map[int]ProblemStat `json:"problem_stats"`
}

type ProblemStat struct {
	Score     int       `json:"score"`
	WA        int       `json:"wa_count"`
	AC        bool      `json:"ac"`
	ACTime    time.Time `json:"ac_time"`
}

type FrozenRank struct {
	ContestID   int       `json:"contest_id"`
	FreezeTime  time.Time `json:"freeze_time"`
	RankData    string    `json:"rank_data"`
}

var (
	db     *sql.DB
	mutex  sync.Mutex
)

const FreezeDuration = time.Hour

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./oj.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	initDB()

	http.HandleFunc("/", staticHandler)
	http.HandleFunc("/api/register", registerHandler)
	http.HandleFunc("/api/login", loginHandler)
	http.HandleFunc("/api/contests", contestsHandler)
	http.HandleFunc("/api/contests/", contestDetailHandler)
	http.HandleFunc("/api/problems/", problemHandler)
	http.HandleFunc("/api/submit", submitHandler)
	http.HandleFunc("/api/submissions/", submissionsHandler)
	http.HandleFunc("/api/rank/", rankHandler)

	fmt.Println("Server starting on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func initDB() {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS contests (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			start_time DATETIME NOT NULL,
			end_time DATETIME NOT NULL,
			is_public BOOLEAN NOT NULL DEFAULT 1,
			problem_list TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS problems (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			difficulty TEXT NOT NULL,
			score INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS test_cases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			problem_id INTEGER NOT NULL,
			input TEXT NOT NULL,
			expected TEXT NOT NULL,
			FOREIGN KEY (problem_id) REFERENCES problems(id)
		)`,
		`CREATE TABLE IF NOT EXISTS submissions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			problem_id INTEGER NOT NULL,
			contest_id INTEGER NOT NULL,
			code TEXT NOT NULL,
			status TEXT NOT NULL,
			score INTEGER NOT NULL DEFAULT 0,
			run_time INTEGER NOT NULL DEFAULT 0,
			memory INTEGER NOT NULL DEFAULT 0,
			submit_time DATETIME NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users(id),
			FOREIGN KEY (problem_id) REFERENCES problems(id),
			FOREIGN KEY (contest_id) REFERENCES contests(id)
		)`,
		`CREATE TABLE IF NOT EXISTS contest_frozen_board (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			contest_id INTEGER NOT NULL UNIQUE,
			freeze_time DATETIME NOT NULL,
			rank_data TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			FOREIGN KEY (contest_id) REFERENCES contests(id)
		)`,
	}

	for _, stmt := range statements {
		_, err := db.Exec(stmt)
		if err != nil {
			log.Fatal(err)
		}
	}

	initSampleData()
}

func initSampleData() {
	var count int
	db.QueryRow("SELECT COUNT(*) FROM problems").Scan(&count)
	if count > 0 {
		return
	}

	problems := []Problem{
		{
			Title:       "A+B Problem",
			Description: "Calculate a + b",
			Difficulty:  "Easy",
			Score:       100,
			TestCases: []TestCase{
				{Input: "1 2", Expected: "3"},
				{Input: "10 20", Expected: "30"},
			},
		},
		{
			Title:       "Sum of Array",
			Description: "Calculate sum of array elements",
			Difficulty:  "Easy",
			Score:       100,
			TestCases: []TestCase{
				{Input: "5\n1 2 3 4 5", Expected: "15"},
				{Input: "3\n10 20 30", Expected: "60"},
			},
		},
		{
			Title:       "Factorial",
			Description: "Calculate n!",
			Difficulty:  "Medium",
			Score:       150,
			TestCases: []TestCase{
				{Input: "5", Expected: "120"},
				{Input: "10", Expected: "3628800"},
			},
		},
	}

	for _, p := range problems {
		res, _ := db.Exec("INSERT INTO problems (title, description, difficulty, score) VALUES (?, ?, ?, ?)",
			p.Title, p.Description, p.Difficulty, p.Score)
		pid, _ := res.LastInsertId()
		for _, tc := range p.TestCases {
			db.Exec("INSERT INTO test_cases (problem_id, input, expected) VALUES (?, ?, ?)",
				pid, tc.Input, tc.Expected)
		}
	}

	startTime := time.Now()
	endTime := startTime.Add(3 * time.Hour)
	db.Exec("INSERT INTO contests (title, start_time, end_time, is_public, problem_list) VALUES (?, ?, ?, ?, ?)",
		"Sample Contest", startTime.Format(time.RFC3339), endTime.Format(time.RFC3339), true, "[1,2,3]")

	db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", "admin", "admin123")
}

func staticHandler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/" {
		path = "/index.html"
	}
	http.ServeFile(w, r, "./static"+path)
}

func getCurrentUser(r *http.Request) (int, string) {
	cookie, err := r.Cookie("user_id")
	if err != nil {
		return 0, ""
	}
	userID, _ := strconv.Atoi(cookie.Value)
	cookie2, _ := r.Cookie("username")
	return userID, cookie2.Value
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var user User
	json.NewDecoder(r.Body).Decode(&user)

	_, err := db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", user.Username, user.Password)
	if err != nil {
		http.Error(w, "Username exists", http.StatusBadRequest)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var user User
	json.NewDecoder(r.Body).Decode(&user)

	var id int
	err := db.QueryRow("SELECT id FROM users WHERE username = ? AND password = ?", user.Username, user.Password).Scan(&id)
	if err != nil {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	http.SetCookie(w, &http.Cookie{Name: "user_id", Value: strconv.Itoa(id), Path: "/"})
	http.SetCookie(w, &http.Cookie{Name: "username", Value: user.Username, Path: "/"})
	json.NewEncoder(w).Encode(map[string]interface{}{"status": "ok", "user_id": id, "username": user.Username})
}

func contestsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, _ := getCurrentUser(r)

	if r.Method == "POST" {
		if userID == 0 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		var contest Contest
		json.NewDecoder(r.Body).Decode(&contest)
		problemList, _ := json.Marshal(contest.ProblemList)
		res, err := db.Exec("INSERT INTO contests (title, start_time, end_time, is_public, problem_list) VALUES (?, ?, ?, ?, ?)",
			contest.Title, contest.StartTime.Format(time.RFC3339), contest.EndTime.Format(time.RFC3339), contest.IsPublic, string(problemList))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		id, _ := res.LastInsertId()
		json.NewEncoder(w).Encode(map[string]int64{"id": id})
		return
	}

	rows, _ := db.Query("SELECT id, title, start_time, end_time, is_public, problem_list FROM contests ORDER BY start_time DESC")
	defer rows.Close()

	var contests []Contest
	for rows.Next() {
		var c Contest
		var startTime, endTime, problemList string
		rows.Scan(&c.ID, &c.Title, &startTime, &endTime, &c.IsPublic, &problemList)
		c.StartTime, _ = time.Parse(time.RFC3339, startTime)
		c.EndTime, _ = time.Parse(time.RFC3339, endTime)
		json.Unmarshal([]byte(problemList), &c.ProblemList)
		contests = append(contests, c)
	}
	json.NewEncoder(w).Encode(contests)
}

func contestDetailHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	pathParts := strings.Split(r.URL.Path, "/")
	contestID, _ := strconv.Atoi(pathParts[3])

	var c Contest
	var startTime, endTime, problemList string
	err := db.QueryRow("SELECT id, title, start_time, end_time, is_public, problem_list FROM contests WHERE id = ?", contestID).
		Scan(&c.ID, &c.Title, &startTime, &endTime, &c.IsPublic, &problemList)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	c.StartTime, _ = time.Parse(time.RFC3339, startTime)
	c.EndTime, _ = time.Parse(time.RFC3339, endTime)
	json.Unmarshal([]byte(problemList), &c.ProblemList)

	now := time.Now()
	started := now.After(c.StartTime)

	var problems []Problem
	for _, pid := range c.ProblemList {
		var p Problem
		db.QueryRow("SELECT id, title, difficulty, score FROM problems WHERE id = ?", pid).
			Scan(&p.ID, &p.Title, &p.Difficulty, &p.Score)
		if started {
			db.QueryRow("SELECT description FROM problems WHERE id = ?", pid).Scan(&p.Description)
			rows, _ := db.Query("SELECT id, input, expected FROM test_cases WHERE problem_id = ?", pid)
			for rows.Next() {
				var tc TestCase
				rows.Scan(&tc.ID, &tc.Input, &tc.Expected)
				p.TestCases = append(p.TestCases, tc)
			}
			rows.Close()
		}
		problems = append(problems, p)
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"contest":  c,
		"problems": problems,
		"started":  started,
	})
}

func problemHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	pathParts := strings.Split(r.URL.Path, "/")
	problemID, _ := strconv.Atoi(pathParts[3])

	var contestID int
	err := db.QueryRow(`
		SELECT c.id FROM contests c 
		JOIN json_each(c.problem_list) 
		WHERE json_each.value = ? 
		LIMIT 1`, problemID).Scan(&contestID)
	
	if err == nil {
		var startTimeStr string
		db.QueryRow("SELECT start_time FROM contests WHERE id = ?", contestID).Scan(&startTimeStr)
		startTime, _ := time.Parse(time.RFC3339, startTimeStr)
		now := time.Now()
		if now.Before(startTime) {
			http.Error(w, "竞赛未开始，题目不可见", http.StatusForbidden)
			return
		}
	}

	var p Problem
	err = db.QueryRow("SELECT id, title, description, difficulty, score FROM problems WHERE id = ?", problemID).
		Scan(&p.ID, &p.Title, &p.Description, &p.Difficulty, &p.Score)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	rows, _ := db.Query("SELECT id, input, expected FROM test_cases WHERE problem_id = ?", problemID)
	defer rows.Close()
	for rows.Next() {
		var tc TestCase
		rows.Scan(&tc.ID, &tc.Input, &tc.Expected)
		p.TestCases = append(p.TestCases, tc)
	}

	json.NewEncoder(w).Encode(p)
}

func judgeCode(code string, testCases []TestCase) (string, int, int) {
	mutex.Lock()
	defer mutex.Unlock()

	tmpFile, err := os.CreateTemp("", "solution*.py")
	if err != nil {
		return "System Error", 0, 0
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.WriteString(code)
	tmpFile.Close()

	maxTime := 0

	for _, tc := range testCases {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, "python3", tmpFile.Name())

		stdin, _ := cmd.StdinPipe()
		stdout, _ := cmd.StdoutPipe()

		start := time.Now()
		if err := cmd.Start(); err != nil {
			return "System Error", 0, 0
		}

		stdin.Write([]byte(tc.Input))
		stdin.Close()

		err := cmd.Wait()
		elapsed := int(time.Since(start).Milliseconds())
		if elapsed > maxTime {
			maxTime = elapsed
		}

		if ctx.Err() == context.DeadlineExceeded {
			return "Time Limit Exceeded", 0, 0
		}

		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				if status, ok := exitErr.Sys().(syscall.WaitStatus); ok {
					if status.Signaled() {
						switch status.Signal() {
						case syscall.SIGKILL, syscall.SIGXCPU:
							return "Time Limit Exceeded", 0, 0
						case syscall.SIGSEGV:
							return "Memory Limit Exceeded", 0, 0
						}
					}
				}
			}
			return "Runtime Error", 0, 0
		}

		output, _ := io.ReadAll(stdout)
		outputStr := strings.TrimSpace(string(output))
		expectedStr := strings.TrimSpace(tc.Expected)
		if outputStr != expectedStr {
			return "Wrong Answer", 0, 0
		}
	}

	return "Accepted", 100, maxTime
}

func submitHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	userID, _ := getCurrentUser(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var sub Submission
	json.NewDecoder(r.Body).Decode(&sub)
	sub.UserID = userID
	sub.SubmitTime = time.Now()
	sub.Status = "Pending"

	var c Contest
	var startTime, endTime string
	db.QueryRow("SELECT start_time, end_time FROM contests WHERE id = ?", sub.ContestID).Scan(&startTime, &endTime)
	c.StartTime, _ = time.Parse(time.RFC3339, startTime)
	c.EndTime, _ = time.Parse(time.RFC3339, endTime)

	now := time.Now()
	if now.Before(c.StartTime) || now.After(c.EndTime) {
		http.Error(w, "Contest not active", http.StatusBadRequest)
		return
	}

	var testCases []TestCase
	rows, _ := db.Query("SELECT input, expected FROM test_cases WHERE problem_id = ?", sub.ProblemID)
	for rows.Next() {
		var tc TestCase
		rows.Scan(&tc.Input, &tc.Expected)
		testCases = append(testCases, tc)
	}
	rows.Close()

	status, score, runTime := judgeCode(sub.Code, testCases)
	sub.Status = status
	sub.Score = score
	sub.RunTime = runTime

	var problemScore int
	db.QueryRow("SELECT score FROM problems WHERE id = ?", sub.ProblemID).Scan(&problemScore)
	if status == "Accepted" {
		sub.Score = problemScore
	} else {
		sub.Score = 0
	}

	res, _ := db.Exec("INSERT INTO submissions (user_id, problem_id, contest_id, code, status, score, run_time, submit_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		sub.UserID, sub.ProblemID, sub.ContestID, sub.Code, sub.Status, sub.Score, sub.RunTime, sub.SubmitTime.Format(time.RFC3339))
	id, _ := res.LastInsertId()
	sub.ID = int(id)

	json.NewEncoder(w).Encode(sub)
}

func submissionsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, _ := getCurrentUser(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pathParts := strings.Split(r.URL.Path, "/")
	contestID, _ := strconv.Atoi(pathParts[3])

	rows, _ := db.Query(`SELECT s.id, s.user_id, u.username, s.problem_id, s.contest_id, s.code, s.status, s.score, s.run_time, s.submit_time 
		FROM submissions s JOIN users u ON s.user_id = u.id 
		WHERE s.user_id = ? AND s.contest_id = ? ORDER BY s.submit_time DESC`, userID, contestID)
	defer rows.Close()

	var subs []Submission
	for rows.Next() {
		var s Submission
		var submitTime string
		rows.Scan(&s.ID, &s.UserID, &s.Username, &s.ProblemID, &s.ContestID, &s.Code, &s.Status, &s.Score, &s.RunTime, &submitTime)
		s.SubmitTime, _ = time.Parse(time.RFC3339, submitTime)
		subs = append(subs, s)
	}
	json.NewEncoder(w).Encode(subs)
}

func saveFrozenRank(contestID int, freezeTime time.Time, ranks []RankItem, problemIDs []int) error {
	rankData := map[string]interface{}{
		"ranks":       ranks,
		"problem_ids": problemIDs,
	}
	jsonData, err := json.Marshal(rankData)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		INSERT OR REPLACE INTO contest_frozen_board (contest_id, freeze_time, rank_data, created_at) 
		VALUES (?, ?, ?, ?)`,
		contestID, freezeTime.Format(time.RFC3339), string(jsonData), time.Now().Format(time.RFC3339))
	return err
}

func getFrozenRank(contestID int) ([]byte, bool) {
	var rankData string
	err := db.QueryRow("SELECT rank_data FROM contest_frozen_board WHERE contest_id = ?", contestID).Scan(&rankData)
	if err != nil {
		return nil, false
	}
	return []byte(rankData), true
}

func calculateRank(contestID int, freezeTime time.Time, useFreeze bool) ([]RankItem, []int, time.Time) {
	var c Contest
	var startTimeStr, endTimeStr string
	db.QueryRow("SELECT start_time, end_time FROM contests WHERE id = ?", contestID).Scan(&startTimeStr, &endTimeStr)
	c.StartTime, _ = time.Parse(time.RFC3339, startTimeStr)
	c.EndTime, _ = time.Parse(time.RFC3339, endTimeStr)

	var problemIDs []int
	var problemListStr string
	db.QueryRow("SELECT problem_list FROM contests WHERE id = ?", contestID).Scan(&problemListStr)
	json.Unmarshal([]byte(problemListStr), &problemIDs)

	userStats := make(map[int]*RankItem)

	rows, _ := db.Query(`SELECT s.user_id, u.username, s.problem_id, s.status, s.score, s.submit_time 
		FROM submissions s JOIN users u ON s.user_id = u.id 
		WHERE s.contest_id = ?`, contestID)
	defer rows.Close()

	now := time.Now()

	for rows.Next() {
		var userID int
		var username string
		var problemID int
		var status string
		var score int
		var submitTimeStr string
		rows.Scan(&userID, &username, &problemID, &status, &score, &submitTimeStr)
		submitTime, _ := time.Parse(time.RFC3339, submitTimeStr)

		if _, ok := userStats[userID]; !ok {
			userStats[userID] = &RankItem{
				UserID:       userID,
				Username:     username,
				ProblemStats: make(map[int]ProblemStat),
			}
		}

		stat := userStats[userID]
		ps := stat.ProblemStats[problemID]

		if useFreeze && submitTime.After(freezeTime) {
			continue
		}

		if status == "Accepted" && !ps.AC {
			ps.AC = true
			ps.Score = score
			ps.ACTime = submitTime
			stat.TotalScore += score
			elapsed := int(submitTime.Sub(c.StartTime).Minutes())
			stat.TotalTime += elapsed + ps.WA*20
			if stat.LastACTime.IsZero() || submitTime.After(stat.LastACTime) {
				stat.LastACTime = submitTime
			}
		} else if status != "Accepted" && !ps.AC {
			ps.WA++
		}
		stat.ProblemStats[problemID] = ps
	}

	var ranks []RankItem
	for _, v := range userStats {
		ranks = append(ranks, *v)
	}

	for i := range ranks {
		for j := i + 1; j < len(ranks); j++ {
			if ranks[j].TotalScore > ranks[i].TotalScore ||
				(ranks[j].TotalScore == ranks[i].TotalScore && ranks[j].TotalTime < ranks[i].TotalTime) ||
				(ranks[j].TotalScore == ranks[i].TotalScore && ranks[j].TotalTime == ranks[i].TotalTime &&
					ranks[j].LastACTime.Before(ranks[i].LastACTime)) {
				ranks[i], ranks[j] = ranks[j], ranks[i]
			}
		}
	}

	return ranks, problemIDs, now
}

func rankHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	pathParts := strings.Split(r.URL.Path, "/")
	contestID, _ := strconv.Atoi(pathParts[3])

	var c Contest
	var startTimeStr, endTimeStr string
	db.QueryRow("SELECT start_time, end_time FROM contests WHERE id = ?", contestID).Scan(&startTimeStr, &endTimeStr)
	c.StartTime, _ = time.Parse(time.RFC3339, startTimeStr)
	c.EndTime, _ = time.Parse(time.RFC3339, endTimeStr)

	now := time.Now()
	freezeTime := c.EndTime.Add(-FreezeDuration)
	isFrozen := now.After(freezeTime) && now.Before(c.EndTime)

	if isFrozen {
		if frozenData, ok := getFrozenRank(contestID); ok {
			var result map[string]interface{}
			json.Unmarshal(frozenData, &result)
			result["is_frozen"] = true
			json.NewEncoder(w).Encode(result)
			return
		}

		ranks, problemIDs, _ := calculateRank(contestID, freezeTime, true)
		saveFrozenRank(contestID, freezeTime, ranks, problemIDs)

		json.NewEncoder(w).Encode(map[string]interface{}{
			"ranks":       ranks,
			"is_frozen":   true,
			"problem_ids": problemIDs,
		})
		return
	}

	ranks, problemIDs, _ := calculateRank(contestID, freezeTime, false)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ranks":       ranks,
		"is_frozen":   false,
		"problem_ids": problemIDs,
	})
}
