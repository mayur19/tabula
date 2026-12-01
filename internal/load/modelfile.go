package load

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"tabula/internal/model"
)

// ModelFile is the JSON description of a model (SPEC §2.6).
type ModelFile struct {
	Name          string           `json:"name"`
	Tables        []TableFile      `json:"tables"`
	Relationships []RelationFile   `json:"relationships"`
	DateTable     *DateTableFile   `json:"dateTable,omitempty"`
	Measures      []DefinitionFile `json:"measures,omitempty"`
	Columns       []DefinitionFile `json:"calculatedColumns,omitempty"`
}

// TableFile describes one table and the CSV file holding its rows.
type TableFile struct {
	Name    string       `json:"name"`
	File    string       `json:"file"`
	Columns []ColumnSpec `json:"columns"`
}

// RelationFile describes one relationship.
type RelationFile struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Active      *bool  `json:"active,omitempty"`
	CrossFilter string `json:"crossFilter,omitempty"`
}

// DateTableFile marks the date table.
type DateTableFile struct {
	Table  string `json:"table"`
	Column string `json:"column"`
}

// DefinitionFile is a measure or calculated column definition.
type DefinitionFile struct {
	Table      string `json:"table"`
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// ReadModelFile parses a model description without loading data.
func ReadModelFile(path string) (*ModelFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var mf ModelFile
	if err := json.Unmarshal(raw, &mf); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &mf, nil
}

// LoadModel reads a model file and every CSV it references. Table files are
// resolved relative to the model file's directory.
func LoadModel(path string) (*model.Model, error) {
	mf, err := ReadModelFile(path)
	if err != nil {
		return nil, err
	}
	return Build(mf, filepath.Dir(path))
}

// Build materialises a parsed model file, reading CSVs relative to dir.
func Build(mf *ModelFile, dir string) (*model.Model, error) {
	m := model.New(mf.Name)
	for _, tf := range mf.Tables {
		f, err := os.Open(filepath.Join(dir, tf.File))
		if err != nil {
			return nil, fmt.Errorf("table %s: %w", tf.Name, err)
		}
		t, err := ReadCSV(f, tf.Name, tf.Columns)
		f.Close()
		if err != nil {
			return nil, err
		}
		if err := m.AddTable(t); err != nil {
			return nil, err
		}
	}
	for _, rf := range mf.Relationships {
		from, err := model.ParseColumnRef(rf.From)
		if err != nil {
			return nil, err
		}
		to, err := model.ParseColumnRef(rf.To)
		if err != nil {
			return nil, err
		}
		cf, err := model.ParseCrossFilter(rf.CrossFilter)
		if err != nil {
			return nil, err
		}
		active := rf.Active == nil || *rf.Active
		if err := m.AddRelationship(model.Relationship{From: from, To: to, Active: active, CrossFilter: cf}); err != nil {
			return nil, err
		}
	}
	if mf.DateTable != nil {
		if err := m.MarkDateTable(mf.DateTable.Table, mf.DateTable.Column); err != nil {
			return nil, err
		}
	}
	for _, d := range mf.Measures {
		if err := m.AddMeasure(model.Measure{Table: d.Table, Name: d.Name, Expression: d.Expression}); err != nil {
			return nil, err
		}
	}
	for _, d := range mf.Columns {
		m.CalcColumns = append(m.CalcColumns, model.CalcColumn{Table: d.Table, Name: d.Name, Expression: d.Expression})
	}
	return m, nil
}

// Describe converts an in-memory model back to a model file whose tables
// live in "<table>.csv" files.
func Describe(m *model.Model) *ModelFile {
	mf := &ModelFile{Name: m.Name}
	for _, t := range m.Tables() {
		tf := TableFile{Name: t.Name, File: t.Name + ".csv"}
		for _, n := range t.ColumnNames() {
			c, _ := t.Column(n)
			tf.Columns = append(tf.Columns, ColumnSpec{Name: n, Type: c.Type().String()})
		}
		mf.Tables = append(mf.Tables, tf)
	}
	for _, r := range m.Relationships {
		active := r.Active
		mf.Relationships = append(mf.Relationships, RelationFile{
			From: r.From.String(), To: r.To.String(), Active: &active, CrossFilter: r.CrossFilter.String(),
		})
	}
	if m.DateTable != "" {
		mf.DateTable = &DateTableFile{Table: m.DateTable, Column: m.DateColumn}
	}
	for _, ms := range m.Measures {
		mf.Measures = append(mf.Measures, DefinitionFile{Table: ms.Table, Name: ms.Name, Expression: ms.Expression})
	}
	for _, c := range m.CalcColumns {
		mf.Columns = append(mf.Columns, DefinitionFile{Table: c.Table, Name: c.Name, Expression: c.Expression})
	}
	return mf
}

// SaveModel writes a model as model.json plus one CSV per table into dir.
func SaveModel(m *model.Model, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, t := range m.Tables() {
		f, err := os.Create(filepath.Join(dir, t.Name+".csv"))
		if err != nil {
			return err
		}
		if err := WriteCSV(f, t); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(Describe(m), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "model.json"), append(raw, '\n'), 0o644)
}
