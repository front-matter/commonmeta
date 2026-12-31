package sqlite

import (
	"errors"
	"slices"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
)

func container(title string, ids ...string) commonmeta.Container {
	c := commonmeta.Container{Type: "Journal", Title: title}
	for i := 0; i < len(ids); i += 2 {
		c.Identifiers = append(c.Identifiers, commonmeta.ContainerIdentifier{IdentifierType: ids[i], Identifier: ids[i+1]})
	}
	return c
}

func writeContainers(t *testing.T, path string, list ...commonmeta.Container) {
	t.Helper()
	_, _, err := writeWith(t.Context(), path, func(w *Writer) error {
		for _, c := range list {
			if err := w.WriteContainer(t.Context(), c); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readContainer(t *testing.T, s *Store, id string) (string, commonmeta.Container) {
	t.Helper()
	r, err := s.Find(t.Context(), id)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	e, err := r.Entity(false)
	if err != nil || e.Container == nil {
		t.Fatalf("%s: not a container, %v", id, err)
	}
	return r.PID, *e.Container
}

func TestContainers(t *testing.T) {
	t.Parallel()
	const openalex, doi = "https://openalex.org/S1", "https://doi.org/10.5555/journal"
	path := create(t, Record{PID: "10.5555/work", Source: Crossref, Raw: []byte(`{"DOI":"10.5555/work"}`)})
	writeContainers(t, path,
		container("From OpenAlex", "OpenAlex", openalex, "ISSN", "2749-9952"),
		container("From DataCite", "DataCite", "a.journal"),
		container("No identifier", "URL", "https://example.org"),
	)
	s := openStore(t, path)
	first, _ := readContainer(t, s, "2749-9952")
	readContainer(t, s, "a.journal")

	// a container with identifiers from both combines them
	combined := container("From Crossref", "DOI", doi, "ISSN", "1234-5679", "ISSN", "2749-9952", "DataCite", "a.journal")
	combined.Country = "DE"
	writeContainers(t, path, combined)
	for _, id := range []string{"S1", "1234-5679", "2749-9952", "10.5555/journal", "a.journal"} {
		pid, c := readContainer(t, s, id)
		if pid != first || c.Title != "From Crossref" || c.Country != "DE" || len(c.Identifiers) != 5 {
			t.Errorf("%s: unexpected container %s %+v", id, pid, c)
		}
	}
	count := 0
	if err := s.Each(t.Context(), Query{Source: Container}, func(Record) error { count++; return nil }); err != nil || count != 1 {
		t.Errorf("want 1 container, got %d, %v", count, err)
	}

	// writing the same container again changes nothing
	before, err := s.Get(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	writeContainers(t, path, combined)
	after, err := s.Get(t.Context(), first)
	if err != nil || after.ID != before.ID {
		t.Errorf("want record %d, got %d, %v", before.ID, after.ID, err)
	}

	for _, id := range []string{"0028-0836", "cern.zenodo", "10.5555/other", "9783161484100"} {
		if _, err := s.Find(t.Context(), id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: want ErrNotFound, got %v", id, err)
		}
	}

	// identifiers are available after importing the database into another one
	other := create(t)
	if _, _, err := importDatabase(t.Context(), other, path, 0); err != nil {
		t.Fatal(err)
	}
	if pid, _ := readContainer(t, openStore(t, other), "S1"); pid != first {
		t.Errorf("want %s, got %s", first, pid)
	}
}

func TestContainersDifferent(t *testing.T) {
	t.Parallel()
	// OpenAlex has the same Wikidata ID for these journals
	const wikidata = "https://www.wikidata.org/entity/Q180445"
	path := create(t)
	writeContainers(t, path,
		container("Nature", "OpenAlex", "https://openalex.org/S1", "ISSN", "0028-0836", "ISSN", "1476-4687", "Wikidata", wikidata),
		container("Nature New Biology", "OpenAlex", "https://openalex.org/S2", "ISSN", "0090-0028", "ISSN", "2058-1092", "Wikidata", wikidata),
		container("Copy of Nature", "OpenAlex", "https://openalex.org/S3", "ISSN", "1476-4687"),
		container("Nature from Crossref", "DOI", "https://doi.org/10.1038/41586", "ISSN", "1476-4687", "ISSN", "0028-0836"),
	)
	s := openStore(t, path)
	for id, want := range map[string]string{
		"0028-0836": "Nature from Crossref", "1476-4687": "Nature from Crossref", "10.1038/41586": "Nature from Crossref", "S1": "Nature from Crossref",
		"2058-1092": "Nature New Biology", "S2": "Nature New Biology", "S3": "Copy of Nature",
	} {
		if _, c := readContainer(t, s, id); c.Title != want {
			t.Errorf("%s: want %s, got %s", id, want, c.Title)
		}
	}
}

// commonmeta-rs links works to their container.
func TestContainersRelations(t *testing.T) {
	t.Parallel()
	path := create(t)
	writeContainers(t, path, container("A", "ISSN", "2749-9952"), container("B", "DataCite", "a.journal"))
	s, err := Create(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	first, _ := readContainer(t, s, "2749-9952")
	second, _ := readContainer(t, s, "a.journal")
	_, err = s.db.ExecContext(t.Context(), `CREATE TABLE pid_relations (source_id TEXT, target_id TEXT, type TEXT, PRIMARY KEY (source_id, target_id, type));
		INSERT INTO pid_relations VALUES ('10.5555/1', ?1, 'hasContainer'), ('10.5555/1', ?2, 'hasContainer'), ('10.5555/2', ?2, 'hasContainer'), ('10.5555/2', ?2, 'References')`, first, second)
	if err != nil {
		t.Fatal(err)
	}
	writeContainers(t, path, container("C", "ISSN", "2749-9952", "DataCite", "a.journal"))
	got, err := s.strings(t.Context(), `SELECT source_id || ' ' || type FROM pid_relations WHERE target_id = ? ORDER BY 1`, first)
	if want := []string{"10.5555/1 hasContainer", "10.5555/2 hasContainer"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("want %v, got %v, %v", want, got, err)
	}
	left, err := s.strings(t.Context(), `SELECT type FROM pid_relations WHERE target_id = ?`, second)
	if want := []string{"References"}; err != nil || !slices.Equal(left, want) {
		t.Errorf("want %v, got %v, %v", want, left, err)
	}
}

func TestContainersOldDatabase(t *testing.T) {
	t.Parallel()
	path := create(t)
	s, err := Create(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.ExecContext(t.Context(), `CREATE TABLE pid_annotations (pid TEXT PRIMARY KEY, issn TEXT)`)
	if err = errors.Join(err, s.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := openStore(t, path).Container(t.Context(), "2749-9952"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	_, _, err = writeWith(t.Context(), path, func(w *Writer) error {
		return w.WriteContainer(t.Context(), container("A", "ISSN", "2749-9952"))
	})
	if err == nil {
		t.Error("want error for a table without the columns for containers")
	}
}
