package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/Wei-Shaw/sub2api/ent/schema/mixins"
)

// QuotaPool stores one shared upstream quota source. Multiple accounts may
// reference the same pool, while each account can reference at most one pool.
type QuotaPool struct {
	ent.Schema
}

func (QuotaPool) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "upstream_quota_pools"}}
}

func (QuotaPool) Mixin() []ent.Mixin {
	return []ent.Mixin{mixins.TimeMixin{}}
}

func (QuotaPool) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(100).NotEmpty(),
		field.String("platform").MaxLen(50).NotEmpty(),
		field.Enum("credential_source").Values("account", "standalone").Default("account"),
		field.Int64("source_account_id").Optional().Nillable(),
		field.String("probe_base_url").MaxLen(500).Optional().Nillable(),
		field.String("probe_api_key_encrypted").SchemaType(map[string]string{dialect.Postgres: "text"}).Optional().Nillable(),
		field.Enum("quota_source").Values("manual", "auto").Default("manual"),
		field.Float("total_limit").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Default(0),
		field.Float("total_used").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Default(0),
		field.Float("remaining_quota").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Default(0),
		field.Time("last_probe_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("fresh_until").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.String("probe_status").MaxLen(20).Default("unknown"),
		field.String("last_error").SchemaType(map[string]string{dialect.Postgres: "text"}).Optional().Nillable(),
		field.Bool("enabled").Default(true),
		field.Int64("version").Default(1),
	}
}

func (QuotaPool) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("accounts", Account.Type).Ref("quota_pool"),
	}
}

func (QuotaPool) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("platform"),
		index.Fields("enabled"),
		index.Fields("probe_status"),
	}
}
