package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

type Movie struct {
	ID       string
	Title    string
	Year     int
	Duration int
	Country  string
	Genre    string
	Director string
}

type MovieStats struct {
	Movie
	RatingCount   int
	AverageRating float64
}

type RaterStats struct {
	ID            string
	MoviesRated   int
	AverageRating float64
}

type Answer struct {
	Question string      `json:"question"`
	Answer   interface{} `json:"answer"`
}

type MovieAnswer struct {
	Title    string  `json:"title"`
	Year     int     `json:"year,omitempty"`
	Duration int     `json:"duration,omitempty"`
	Rating   float64 `json:"rating,omitempty"`
	Count    int     `json:"count,omitempty"`
}

type RaterAnswer struct {
	RaterID       string  `json:"rater_id"`
	MoviesRated   int     `json:"movies_rated,omitempty"`
	AverageRating float64 `json:"average_rating,omitempty"`
}

type TopRatedMovieAnswer struct {
	Title         string  `json:"title"`
	AverageRating float64 `json:"average_rating"`
}

type GenreAnswer struct {
	Genre         string  `json:"genre"`
	Count         int     `json:"count,omitempty"`
	AverageRating float64 `json:"average_rating,omitempty"`
}

type YearAnswer struct {
	Year  int `json:"year"`
	Count int `json:"count"`
}

var allAnswers map[string]interface{}

func main() {
	movies, err := loadMovies("movies.csv")
	if err != nil {
		log.Fatalf("Error %v", err)
	}
	movieStats, raterStats, err := processRatings("ratings.csv", movies)
	if err != nil {
		log.Fatalf("Error %v", err)
	}

	// Generate all answers
	allAnswers = generateAllAnswers(movieStats, raterStats, movies)

	// Setup HTTP server
	http.HandleFunc("/answers", answersHandler)

	fmt.Println("Server starting on http://localhost:8081")
	fmt.Println("Available endpoints:")
	fmt.Println("  GET /answers - Get all answers")
	fmt.Println("  GET /answers?question=1a - Get specific question answer")
	log.Fatal(http.ListenAndServe(":8081", nil))
}

func answersHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	question := r.URL.Query().Get("question")

	if question == "" {
		// Return all answers
		json.NewEncoder(w).Encode(allAnswers)
		return
	}

	// Return specific question answer
	if answer, ok := allAnswers[question]; ok {
		response := map[string]interface{}{
			"question": question,
			"answer":   answer,
		}
		json.NewEncoder(w).Encode(response)
	} else {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "Question not found",
		})
	}
}

func generateAllAnswers(movieStats []MovieStats, raterStats []RaterStats, movies map[string]Movie) map[string]interface{} {
	answers := make(map[string]interface{})

	// 1a. Top 5 Movies by Duration
	sortedByDuration := make([]MovieStats, len(movieStats))
	copy(sortedByDuration, movieStats)
	sort.Slice(sortedByDuration, func(i, j int) bool {
		if sortedByDuration[i].Duration != sortedByDuration[j].Duration {
			return sortedByDuration[i].Duration > sortedByDuration[j].Duration
		}
		return sortedByDuration[i].Title < sortedByDuration[j].Title
	})
	answers["1a"] = getTop5Movies(sortedByDuration, func(m MovieStats) MovieAnswer {
		return MovieAnswer{Title: m.Title, Duration: m.Duration}
	})

	// 1b. Top 5 Movies by Year of Release
	sortedByYear := make([]MovieStats, len(movieStats))
	copy(sortedByYear, movieStats)
	sort.Slice(sortedByYear, func(i, j int) bool {
		if sortedByYear[i].Year != sortedByYear[j].Year {
			return sortedByYear[i].Year < sortedByYear[j].Year
		}
		return sortedByYear[i].Title < sortedByYear[j].Title
	})
	answers["1b"] = getTop5Movies(sortedByYear, func(m MovieStats) MovieAnswer {
		return MovieAnswer{Title: m.Title, Year: m.Year}
	})

	// 1c. Top 5 Movies by Average Rating
	var ratedMovies []MovieStats
	for _, m := range movieStats {
		if m.RatingCount >= 5 {
			ratedMovies = append(ratedMovies, m)
		}
	}
	sort.Slice(ratedMovies, func(i, j int) bool {
		if ratedMovies[i].AverageRating != ratedMovies[j].AverageRating {
			return ratedMovies[i].AverageRating > ratedMovies[j].AverageRating
		}
		return ratedMovies[i].Title < ratedMovies[j].Title
	})
	answers["1c"] = getTop5Movies(ratedMovies, func(m MovieStats) MovieAnswer {
		return MovieAnswer{Title: m.Title, Rating: m.AverageRating}
	})

	// 1d. Top 5 Movies by Number of Ratings
	sortedByRatingCount := make([]MovieStats, len(movieStats))
	copy(sortedByRatingCount, movieStats)
	sort.Slice(sortedByRatingCount, func(i, j int) bool {
		if sortedByRatingCount[i].RatingCount != sortedByRatingCount[j].RatingCount {
			return sortedByRatingCount[i].RatingCount > sortedByRatingCount[j].RatingCount
		}
		return sortedByRatingCount[i].Title < sortedByRatingCount[j].Title
	})
	answers["1d"] = getTop5Movies(sortedByRatingCount, func(m MovieStats) MovieAnswer {
		return MovieAnswer{Title: m.Title, Count: m.RatingCount}
	})

	// 2. Unique Raters
	answers["2"] = map[string]int{"total_unique_raters": len(raterStats)}

	// 3a. Most Movies Rated
	sortedByMoviesRated := make([]RaterStats, len(raterStats))
	copy(sortedByMoviesRated, raterStats)
	sort.Slice(sortedByMoviesRated, func(i, j int) bool {
		if sortedByMoviesRated[i].MoviesRated != sortedByMoviesRated[j].MoviesRated {
			return sortedByMoviesRated[i].MoviesRated > sortedByMoviesRated[j].MoviesRated
		}
		return sortedByMoviesRated[i].ID < sortedByMoviesRated[j].ID
	})
	answers["3a"] = getTop5Raters(sortedByMoviesRated, func(r RaterStats) RaterAnswer {
		return RaterAnswer{RaterID: r.ID, MoviesRated: r.MoviesRated}
	})

	// 3b. Highest Average Rating
	var activeRaters []RaterStats
	for _, r := range raterStats {
		if r.MoviesRated >= 5 {
			activeRaters = append(activeRaters, r)
		}
	}
	sort.Slice(activeRaters, func(i, j int) bool {
		if activeRaters[i].AverageRating != activeRaters[j].AverageRating {
			return activeRaters[i].AverageRating > activeRaters[j].AverageRating
		}
		return activeRaters[i].ID < activeRaters[j].ID
	})
	answers["3b"] = getTop5Raters(activeRaters, func(r RaterStats) RaterAnswer {
		return RaterAnswer{RaterID: r.ID, AverageRating: r.AverageRating}
	})

	// 4a. Top Rated Movie by Director 'Michael Bay'
	answers["4a"] = getTopRatedMovieByCriteria(movieStats, func(m MovieStats) bool {
		return strings.Contains(m.Director, "Michael Bay")
	})

	// 4b. Top Rated Movie in 'Comedy' Genre
	answers["4b"] = getTopRatedMovieByCriteria(movieStats, func(m MovieStats) bool {
		return strings.Contains(m.Genre, "Comedy")
	})

	// 4c. Top Rated Movie in 2013
	answers["4c"] = getTopRatedMovieByCriteria(movieStats, func(m MovieStats) bool {
		return m.Year == 2013
	})

	// 4d. Top Rated Movie in 'India'
	answers["4d"] = getTopRatedMovieByCriteria(movieStats, func(m MovieStats) bool {
		return strings.Contains(m.Country, "India")
	})

	// 5. Favorite Genre of 1040
	answers["5"] = getFavoriteGenre("1040", "ratings.csv", movies)

	// 6. Highest Average Genre Rating
	answers["6"] = getHighestRatedGenreForRater("1040", "ratings.csv", movies)

	// 7. Action Movie Year
	answers["7"] = getSecondHighestActionMovieYear(movieStats)

	// 8. Highly Rated Movie Count
	answers["8"] = getMoviesWithHighRatings("ratings.csv")

	return answers
}

func getTop5Movies(stats []MovieStats, mapper func(m MovieStats) MovieAnswer) []MovieAnswer {
	limit := 5
	if len(stats) < 5 {
		limit = len(stats)
	}
	result := make([]MovieAnswer, limit)
	for i := 0; i < limit; i++ {
		result[i] = mapper(stats[i])
	}
	return result
}

func getTop5Raters(stats []RaterStats, mapper func(r RaterStats) RaterAnswer) []RaterAnswer {
	limit := 5
	if len(stats) < 5 {
		limit = len(stats)
	}
	result := make([]RaterAnswer, limit)
	for i := 0; i < limit; i++ {
		result[i] = mapper(stats[i])
	}
	return result
}

func getTopRatedMovieByCriteria(stats []MovieStats, filter func(m MovieStats) bool) interface{} {
	var topMovie MovieStats
	found := false
	maxRating := -1.0

	for _, movie := range stats {
		if movie.RatingCount >= 5 && filter(movie) {
			if !found || movie.AverageRating > maxRating {
				maxRating = movie.AverageRating
				topMovie = movie
				found = true
			}
		}
	}

	if found {
		return TopRatedMovieAnswer{
			Title:         topMovie.Title,
			AverageRating: topMovie.AverageRating,
		}
	}
	return nil
}

func getFavoriteGenre(raterID string, ratingsFilename string, movies map[string]Movie) interface{} {
	file, err := os.Open(ratingsFilename)
	if err != nil {
		return nil
	}
	defer file.Close()

	reader := csv.NewReader(file)
	if _, err := reader.Read(); err != nil {
		return nil
	}

	genreCounts := make(map[string]int)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		if record[0] == raterID {
			movieID := record[1]
			if movie, ok := movies[movieID]; ok {
				genres := strings.Split(movie.Genre, ",")
				for _, genre := range genres {
					trimmedGenre := strings.TrimSpace(genre)
					if trimmedGenre != "" {
						genreCounts[trimmedGenre]++
					}
				}
			}
		}
	}

	if len(genreCounts) == 0 {
		return nil
	}

	var favoriteGenre string
	maxCount := 0
	for genre, count := range genreCounts {
		if count > maxCount {
			maxCount = count
			favoriteGenre = genre
		}
	}

	return GenreAnswer{Genre: favoriteGenre, Count: maxCount}
}

func getHighestRatedGenreForRater(raterID string, ratingsFilename string, movies map[string]Movie) interface{} {
	file, err := os.Open(ratingsFilename)
	if err != nil {
		return nil
	}
	defer file.Close()

	reader := csv.NewReader(file)
	if _, err := reader.Read(); err != nil {
		return nil
	}

	genreRatings := make(map[string]ratingInfo)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		if record[0] == raterID {
			movieID := record[1]
			ratingVal, err := strconv.ParseFloat(record[2], 64)
			if err != nil {
				continue
			}

			if movie, ok := movies[movieID]; ok {
				genres := strings.Split(movie.Genre, ",")
				for _, genre := range genres {
					trimmedGenre := strings.TrimSpace(genre)
					if trimmedGenre != "" {
						info := genreRatings[trimmedGenre]
						info.sum += ratingVal
						info.count++
						genreRatings[trimmedGenre] = info
					}
				}
			}
		}
	}

	var bestGenre string
	highestAvg := -1.0

	for genre, info := range genreRatings {
		if info.count >= 5 {
			avg := info.sum / float64(info.count)
			if avg > highestAvg {
				highestAvg = avg
				bestGenre = genre
			}
		}
	}

	if bestGenre != "" {
		return GenreAnswer{Genre: bestGenre, AverageRating: highestAvg}
	}
	return nil
}

func getSecondHighestActionMovieYear(stats []MovieStats) interface{} {
	yearCounts := make(map[int]int)

	for _, movie := range stats {
		if strings.Contains(movie.Genre, "Action") &&
			strings.Contains(movie.Country, "USA") &&
			movie.AverageRating >= 6.5 &&
			movie.Duration < 120 &&
			movie.Year > 0 {
			yearCounts[movie.Year]++
		}
	}

	if len(yearCounts) < 2 {
		return nil
	}

	type yearlyCount struct {
		Year  int
		Count int
	}
	var counts []yearlyCount
	for year, count := range yearCounts {
		counts = append(counts, yearlyCount{Year: year, Count: count})
	}

	sort.Slice(counts, func(i, j int) bool {
		return counts[i].Count > counts[j].Count
	})

	secondHighest := counts[1]
	return YearAnswer{Year: secondHighest.Year, Count: secondHighest.Count}
}

func getMoviesWithHighRatings(ratingsFilename string) interface{} {
	file, err := os.Open(ratingsFilename)
	if err != nil {
		return nil
	}
	defer file.Close()

	reader := csv.NewReader(file)
	if _, err := reader.Read(); err != nil {
		return nil
	}

	highRatingsCount := make(map[string]int)

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		movieID := record[1]
		ratingVal, err := strconv.ParseFloat(record[2], 64)
		if err != nil {
			continue
		}

		if ratingVal >= 7 {
			highRatingsCount[movieID]++
		}
	}

	movieCounter := 0
	for _, count := range highRatingsCount {
		if count >= 5 {
			movieCounter++
		}
	}

	return map[string]int{"count": movieCounter}
}

func loadMovies(filename string) (map[string]Movie, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	if _, err := reader.Read(); err != nil {
		return nil, err
	}

	movies := make(map[string]Movie)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("Skipping %s: %v", filename, err)
			continue
		}

		year, _ := strconv.Atoi(record[2])
		duration, _ := strconv.Atoi(record[6])

		movieID := record[0]
		movies[movieID] = Movie{
			ID:       movieID,
			Title:    record[1],
			Year:     year,
			Country:  record[3],
			Genre:    record[4],
			Director: record[5],
			Duration: duration,
		}
	}
	return movies, nil
}

type ratingInfo struct {
	sum   float64
	count int
}

func processRatings(filename string, movies map[string]Movie) ([]MovieStats, []RaterStats, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	if _, err := reader.Read(); err != nil {
		return nil, nil, err
	}

	movieRatings := make(map[string]ratingInfo)
	raterActivity := make(map[string]ratingInfo)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("Skipping %s: %v", filename, err)
			continue
		}

		raterID := record[0]
		movieID := record[1]
		ratingVal, err := strconv.ParseFloat(record[2], 64)
		if err != nil {
			continue
		}

		mInfo := movieRatings[movieID]
		mInfo.sum += ratingVal
		mInfo.count++
		movieRatings[movieID] = mInfo

		rInfo := raterActivity[raterID]
		rInfo.sum += ratingVal
		rInfo.count++
		raterActivity[raterID] = rInfo
	}

	var movieStats []MovieStats
	for id, movie := range movies {
		stat := MovieStats{Movie: movie}
		if rating, ok := movieRatings[id]; ok {
			stat.RatingCount = rating.count
			if rating.count > 0 {
				stat.AverageRating = rating.sum / float64(rating.count)
			}
		}
		movieStats = append(movieStats, stat)
	}

	var raterStats []RaterStats
	for id, info := range raterActivity {
		stat := RaterStats{
			ID:          id,
			MoviesRated: info.count,
		}
		if info.count > 0 {
			stat.AverageRating = info.sum / float64(info.count)
		}
		raterStats = append(raterStats, stat)
	}

	return movieStats, raterStats, nil
}
