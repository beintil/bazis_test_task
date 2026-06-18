package domain

type Pagination struct {
	Limit  int
	Offset int
}

type PageMeta struct {
	Limit  int
	Offset int
	Page   int
	Total  int
}
