package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"
)

const (
	baseURL = "http://localhost:6333"
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

func doRequest(method, url string, body any) ([]byte, error) {
	var buf bytes.Buffer

	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}

	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	data, _ := io.ReadAll((res.Body))

	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", res.StatusCode, string(data))
	}

	return data, nil
}

func createCollections(name string, vector int, dist string) error {
	url := baseURL + "/collections/" + name

	body := map[string]any{
		"vectors": map[string]any{
			"size":     vector,
			"distance": dist,
		},
	}

	_, err := doRequest("PUT", url, body)
	return err
}

func upsertCollection(name string, collections []map[string]any) error {
	url := fmt.Sprintf("%s/collections/%s/points?wait=true", baseURL, name)

	body := map[string]any{
		"points": collections,
	}
	_, err := doRequest("PUT", url, body)
	return err
}

func searchVector(name string, queries []float32) (string, error) {
	url := fmt.Sprintf("%s/collections/%s/points/search", baseURL, name)

	body := map[string]any{
		"vector":       queries,
		"limit":        1,
		"with_payload": true,
	}

	responseBody, err := doRequest("POST", url, body)
	if err != nil {
		return "", err
	}

	var resp struct {
		Result []struct {
			Payload map[string]any `json:"payload"`
		} `json:"result"`
	}

	if err := json.Unmarshal(responseBody, &resp); err != nil {
		return "", err
	}

	if len(resp.Result) == 0 {
		return "", errors.New("no result")
	}

	title, _ := resp.Result[0].Payload["title"].(string)

	return title, nil
}

func deleteCollections(name string) {
	_, _ = doRequest("DELETE", fmt.Sprintf("%s/collections/%s", baseURL, name), nil)
}

func BulkInsert(ctx context.Context, collection string, vectors [][]float32, payloads []map[string]interface{}, batchSize int) error {
	if len(vectors) != len(payloads) {
		return errors.New("vectors and payloads length mismatch")
	}

	total := len(vectors)
	var wg sync.WaitGroup
	errCh := make(chan error, total/batchSize+1)

	for start := 0; start < total; start += batchSize {
		end := start + batchSize
		if end > total {
			end = total
		}

		batchVec := vectors[start:end]
		batchPayloadd := payloads[start:end]

		wg.Add(1)
		go func(start int, v [][]float32, p []map[string]any) {
			defer wg.Done()

			points := make([]map[string]any, 0, len(v))

			for i := range v {
				points = append(points, map[string]any{
					"id":      start + i + 10000,
					"vector":  v[i],
					"payload": p[i],
				})
			}

			if err := upsertCollection(collection, points); err != nil {
				errCh <- fmt.Errorf("batch %d failed: %w", start, err)
			}
		}(start, batchVec, batchPayloadd)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		return err
	}
	return nil
}

func main() {
	ctx := context.Background()
	articleCol := "articles"
	fmt.Println("delete Collection Lawas.....")
	deleteCollections(articleCol)
	fmt.Println("Membuat Collection.....")
	_ = createCollections(articleCol, 4, "Cosine")
	fmt.Println("Insert 3 sample Collection.....")

	collections := []map[string]any{
		{
			"id":     1,
			"vector": []float32{0.01, 0.02, 0.03, 0.04},
			"payload": map[string]any{
				"title": "Collection 1",
			},
		},
		{
			"id":     2,
			"vector": []float32{0.11, 0.12, 0.13, 0.14},
			"payload": map[string]any{
				"title": "Collection 2",
			},
		},
		{
			"id":     3,
			"vector": []float32{0.1, 0.2, 0.3, 0.4},
			"payload": map[string]any{
				"title": "Collection 3",
			},
		},
	}

	if err := upsertCollection(articleCol, collections); err != nil {
		panic(err)
	}

	fmt.Println("Vector Search.....")

	titles, err := searchVector(articleCol, []float32{0.1, 0.2, 0.3, 0.4})
	if err != nil {
		panic(err)
	}
	fmt.Println("Artikel yang paling mirip: ", titles)

	embCol := "embed128"
	fmt.Println("1000 Embedding dgn panjang 128")

	fmt.Println("delete Collection Lawas.....")
	deleteCollections(embCol)

	fmt.Println("Membuat Collection Embed 128.....")
	if err := createCollections(embCol, 128, "Cosine"); err != nil {
		panic(fmt.Errorf("buat embbed 128 collection failed: %w", err))
	}

	fmt.Println("Collection Embed 128 terbuat.....")

	fmt.Println("Generate 1000 Embed 128.....")
	const n = 1000
	vectors := make([][]float32, n)
	payloads := make([]map[string]interface{}, n)

	for i := 0; i < n; i++ {
		v := make([]float32, 128)
		for j := 0; j < 128; j++ {
			v[j] = rand.Float32()
		}
		vectors[i] = v
		payloads[i] = map[string]interface{}{
			"title": fmt.Sprintf("auto-%d", i+1),
		}
	}

	fmt.Println("Bulk Insert.....")
	if err := BulkInsert(ctx, embCol, vectors, payloads, 100); err != nil {
		panic(err)
	}
	fmt.Println("Bulk Insert Success.....")

}
