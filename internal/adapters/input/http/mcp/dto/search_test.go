package dto

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── SearchProductsInput ────────────────────────────────────────────────────

func TestSearchProductsInput_MarshalJSON_OmitsZeroOptionalFields(t *testing.T) {
	in := SearchProductsInput{Query: "Cell phones brand Iphone"}

	b, err := json.Marshal(in)
	require.NoError(t, err)

	assert.JSONEq(t, `{"query":"Cell phones brand Iphone"}`, string(b))
}

func TestSearchProductsInput_MarshalJSON_IncludesProvidedOptionalFields(t *testing.T) {
	in := SearchProductsInput{
		Query:      "Cell phones brand Iphone",
		TenantID:   "ITTI-SHOPS",
		NumResults: 20,
		Page:       2,
	}

	b, err := json.Marshal(in)
	require.NoError(t, err)

	assert.JSONEq(t, `{
		"query": "Cell phones brand Iphone",
		"tenant_id": "ITTI-SHOPS",
		"num_results": 20,
		"page": 2
	}`, string(b))
}

func TestSearchProductsInput_UnmarshalJSON(t *testing.T) {
	raw := `{"query":"Laptops","tenant_id":"OTHER-TENANT","num_results":5,"page":3}`

	var in SearchProductsInput
	require.NoError(t, json.Unmarshal([]byte(raw), &in))

	assert.Equal(t, "Laptops", in.Query)
	assert.Equal(t, "OTHER-TENANT", in.TenantID)
	assert.Equal(t, 5, in.NumResults)
	assert.Equal(t, 3, in.Page)
}

func TestSearchProductsInput_UnmarshalJSON_OnlyRequiredField(t *testing.T) {
	raw := `{"query":"Laptops"}`

	var in SearchProductsInput
	require.NoError(t, json.Unmarshal([]byte(raw), &in))

	assert.Equal(t, "Laptops", in.Query)
	assert.Empty(t, in.TenantID)
	assert.Zero(t, in.NumResults)
	assert.Zero(t, in.Page)
}

// ─── Product ────────────────────────────────────────────────────────────────

func TestProduct_MarshalUnmarshalJSON(t *testing.T) {
	p := Product{
		ID:       "1",
		Slug:     "iphone-15",
		Name:     "iPhone 15",
		ImageURL: "https://example.com/iphone15.png",
		Price:    999.99,
		Currency: "USD",
		HasStock: true,
		IsActive: true,
	}

	b, err := json.Marshal(p)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"id": "1",
		"slug": "iphone-15",
		"name": "iPhone 15",
		"image_url": "https://example.com/iphone15.png",
		"price": 999.99,
		"currency": "USD",
		"has_stock": true,
		"is_active": true
	}`, string(b))

	var got Product
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, p, got)
}

// ─── SearchProductsOutput ───────────────────────────────────────────────────

func TestSearchProductsOutput_MarshalJSON_WithProducts(t *testing.T) {
	out := SearchProductsOutput{
		Products: []Product{
			{ID: "1", Name: "iPhone 15"},
			{ID: "2", Name: "iPhone 15 Pro"},
		},
		Count: 2,
	}

	b, err := json.Marshal(out)
	require.NoError(t, err)

	var got SearchProductsOutput
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, out, got)
}

func TestSearchProductsOutput_MarshalJSON_EmptyResults(t *testing.T) {
	out := SearchProductsOutput{
		Products: []Product{},
		Count:    0,
	}

	b, err := json.Marshal(out)
	require.NoError(t, err)

	assert.JSONEq(t, `{"products":[],"count":0}`, string(b))
}
