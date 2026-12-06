package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	_ "gopherforge.app/sqlite"
)

type Reading struct {
	Device string  `json:"device"`
	ID     string  `json:"id"`
	Millis int64   `json:"ms"`
	TempC  float64 `json:"tempC"`
}

func seed(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS readings (device TEXT NOT NULL,
 id TEXT NOT NULL, ms INTEGER NOT NULL CHECK(ms >= 0), temp_c REAL NOT NULL,
 PRIMARY KEY(device, id)) STRICT`); err != nil {
		return err
	}
	_, err := db.Exec(`INSERT INTO readings(device,id,ms,temp_c)
 VALUES ('board-a','s-2',400,21.1), ('board-a','s-1',100,20.5), ('board-b','s-1',140,18.3)
 ON CONFLICT(device,id) DO NOTHING`)
	return err
}

func api(db *sql.DB) *gin.Engine {
	r := gin.New()
	r.GET("/telemetry", func(c *gin.Context) {
		out, err := samples(db, c.Query("device"))
		if err != nil {
			c.JSON(500, map[string]string{"error": "telemetry unavailable"})
			return
		}
		c.JSON(200, out)
	})
	return r
}

func samples(db *sql.DB, device string) ([]Reading, error) {
	rows, err := db.Query(`SELECT device,id,ms,temp_c FROM readings
 WHERE device = ? ORDER BY ms,id LIMIT 100`, device)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reading{}
	for rows.Next() {
		var row Reading
		if err := rows.Scan(&row.Device, &row.ID, &row.Millis, &row.TempC); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func main() {
	db, err := sql.Open("sqlite", "telemetry-demo.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := seed(db); err != nil {
		log.Fatal(err)
	}
	r := api(db)
	for _, path := range []string{"/telemetry?device=board-a", "/telemetry?device=missing"} {
		res := httptest.NewRecorder()
		r.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		fmt.Printf("GET %s → %d %s\n", path, res.Code, res.Body.String())
	}
}
