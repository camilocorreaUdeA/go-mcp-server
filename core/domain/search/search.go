package search

type SearchCommandOptions struct {
	NumResults int
	Page       int
}

type SearchCommandRequest struct {
	Query   string
	Options SearchCommandOptions
}

type SearchCommand struct {
	Tenant   string
	Requests []*SearchCommandRequest
}

type CatalogProduct struct {
	Id       string
	Slug     string
	Name     string
	ImageURL string
	Price    float64
	Currency string
	HasStock bool
	IsActive bool
}
