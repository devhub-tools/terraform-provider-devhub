// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"
	devhub "terraform-provider-devhub/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                   = &databaseResource{}
	_ resource.ResourceWithConfigure      = &databaseResource{}
	_ resource.ResourceWithImportState    = &databaseResource{}
	_ resource.ResourceWithValidateConfig = &databaseResource{}
)

func DatabaseResource() resource.Resource {
	return &databaseResource{}
}

// DatabaseResourceModel describes the resource data model.
type databaseResourceModel struct {
	Id                    types.String               `tfsdk:"id"`
	Name                  types.String               `tfsdk:"name"`
	Adapter               types.String               `tfsdk:"adapter"`
	Hostname              types.String               `tfsdk:"hostname"`
	Port                  types.Int64                `tfsdk:"port"`
	Database              types.String               `tfsdk:"database"`
	Ssl                   types.Bool                 `tfsdk:"ssl"`
	Cacertfile            types.String               `tfsdk:"cacertfile"`
	Keyfile               types.String               `tfsdk:"keyfile"`
	KeyfileWo             types.String               `tfsdk:"keyfile_wo"`
	KeyfileWoVersion      types.Int64                `tfsdk:"keyfile_wo_version"`
	Certfile              types.String               `tfsdk:"certfile"`
	VerifyServerHostname  types.Bool                 `tfsdk:"verify_server_hostname"`
	HostingProvider       types.String               `tfsdk:"hosting_provider"`
	BundledCa             types.String               `tfsdk:"bundled_ca"`
	RestrictAccess        types.Bool                 `tfsdk:"restrict_access"`
	ReviewBypassAllowed   types.Bool                 `tfsdk:"review_bypass_allowed"`
	UnredactedRunsAllowed types.Bool                 `tfsdk:"unredacted_runs_allowed"`
	AccessRequestsAllowed types.Bool                 `tfsdk:"access_requests_allowed"`
	Group                 types.String               `tfsdk:"group"`
	SlackChannel          types.String               `tfsdk:"slack_channel"`
	TunnelId              types.String               `tfsdk:"tunnel_id"`
	AiEnabled             types.Bool                 `tfsdk:"ai_enabled"`
	AiReadOnly            types.Bool                 `tfsdk:"ai_read_only"`
	AiMaxRows             types.Int64                `tfsdk:"ai_max_rows"`
	AiTimeout             types.Int64                `tfsdk:"ai_timeout"`
	Srv                   types.Bool                 `tfsdk:"srv"`
	AuthSource            types.String               `tfsdk:"auth_source"`
	ReplicaSet            types.String               `tfsdk:"replica_set"`
	SchemaSampling        types.Bool                 `tfsdk:"schema_sampling"`
	Credentials           []databaseCredentialModel  `tfsdk:"credentials"`
	CredentialIds         types.Map                  `tfsdk:"credential_ids"`
	ConnectionParameters  []connectionParameterModel `tfsdk:"connection_parameters"`
}

type connectionParameterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type databaseCredentialModel struct {
	Id                types.String `tfsdk:"id"`
	Username          types.String `tfsdk:"username"`
	Password          types.String `tfsdk:"password"`
	PasswordWo        types.String `tfsdk:"password_wo"`
	PasswordWoVersion types.Int64  `tfsdk:"password_wo_version"`
	ReviewsRequired   types.Int64  `tfsdk:"reviews_required"`
	DefaultCredential types.Bool   `tfsdk:"default_credential"`
	AiAllowed         types.Bool   `tfsdk:"ai_allowed"`
	Timeout           types.Int64  `tfsdk:"timeout"`
}

type databaseResource struct {
	client *devhub.Client
}

func (r *databaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_querydesk_database"
}

func (r *databaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "A QueryDesk database. A database added from Google Cloud is managed in QueryDesk, not by this resource: " +
			"its credentials sign in with IAM and have no password, and Devhub refuses changes to its route.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Database id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name for users to use to identity the database.",
				Required:            true,
			},
			"adapter": schema.StringAttribute{
				MarkdownDescription: "The adapter to use to establish the connection. Currently only `POSTGRES`, `MYSQL`, `CLICKHOUSE`, `SQLSERVER`, `ORACLE`, `MONGODB`, `COCKROACHDB`, `TIDB`, `OCEANBASE`, `TIMESCALEDB`, `MARIADB`, `REDSHIFT`, `STARROCKS`, `DORIS`, and `ALLOYDB` are supported.",
				Required:            true,
			},
			"port": schema.Int64Attribute{
				MarkdownDescription: "The port to connect to the database on, if not specified the default port for the database type will be used.",
				Optional:            true,
			},
			"database": schema.StringAttribute{
				MarkdownDescription: "The name of the database to connect to.",
				Required:            true,
			},
			"hostname": schema.StringAttribute{
				MarkdownDescription: "The hostname for connecting to the database, either an ip or url.",
				Required:            true,
			},
			"ssl": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to turn on ssl connections for this database.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"cacertfile": schema.StringAttribute{
				MarkdownDescription: "The server ca cert to use with ssl connections, `ssl` must be set to `true`.",
				Optional:            true,
				Sensitive:           true,
			},
			"keyfile": schema.StringAttribute{
				MarkdownDescription: "The client key to use with ssl connections, `ssl` must be set to `true`. Conflicts with `keyfile_wo`.",
				Optional:            true,
				Sensitive:           true,
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("keyfile_wo")),
				},
			},
			"keyfile_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only `keyfile`, never stored in plan or state, so it can come from an ephemeral resource. Bump `keyfile_wo_version` to send a new value. Requires Terraform 1.11 or later.",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"keyfile_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Change this to send the current `keyfile_wo` to Devhub. Terraform can't see a change to a write-only value, so without it a rotated key only goes out with the next change to this database.",
				Optional:            true,
				Validators: []validator.Int64{
					int64validator.AlsoRequires(path.MatchRoot("keyfile_wo")),
				},
			},
			"certfile": schema.StringAttribute{
				MarkdownDescription: "The client cert to use with ssl connections, `ssl` must be set to `true`.",
				Optional:            true,
				Sensitive:           true,
			},
			"verify_server_hostname": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to also verify that the server certificate matches the `hostname` being connected to (Postgres `sslmode=verify-full`). Requires `cacertfile` or `bundled_ca`; without either the connection is encrypt-only and nothing is verified. Leave `false` for managed services that present a certificate not matching the endpoint hostname, such as Cloud SQL.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"hosting_provider": schema.StringAttribute{
				MarkdownDescription: "The managed service the database runs on, such as `amazon_rds`. Set from `hostname` when left out, and kept when `hostname` matches no provider. Setting it changes no SSL setting. Requires Devhub v3.2.0 or later.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					useStateUnlessAddressChanges{},
				},
				Validators: []validator.String{
					stringvalidator.OneOf(
						"amazon_rds", "google_cloud_sql", "google_alloydb", "azure", "neon", "supabase", "planetscale",
						"cockroach_cloud", "tidb_cloud", "aiven", "digitalocean", "render", "railway", "heroku",
					),
				},
			},
			"bundled_ca": schema.StringAttribute{
				MarkdownDescription: "A server CA that ships with Devhub: `amazon_rds`, `supabase` or `public_roots`, the certificate authorities the Devhub install's operating system trusts. Used only when `cacertfile` is empty. Leaving it out keeps the database's current value. Requires Devhub v3.2.0 or later.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("amazon_rds", "supabase", "public_roots"),
				},
			},
			"restrict_access": schema.BoolAttribute{
				MarkdownDescription: "Whether access to this database should be explicitly granted to users or if any authenticated user can access it. Setting it to `false` removes the database's temporary access and turns access requests off.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"review_bypass_allowed": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to let a super admin run their own query that hasn't met the `reviews_required` on its credential, by explicitly acknowledging the override. Only a super admin can, holding approve on the database is not enough, and every bypass is recorded against the query, shown in the audit log, and posted to `slack_channel`. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			// No default, because a static one would be sent on every apply and turn the setting
			// off on a database that had it on before this attribute existed.
			"unredacted_runs_allowed": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to let members ask to run one of their own queries once with nothing redacted. Each request needs at least one peer review and changes no data protection policy. Leaving it out keeps the database's current value, which is `true` for databases created before Devhub v2.46.0 and `false` for databases created since. Requires Devhub v2.46.0 or later.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			// No UseStateForUnknown: the server turns it off with restrict_access, so the value
			// after an apply is the server's, never a mismatch with the state before it.
			"access_requests_allowed": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to let members who can't query the database request temporary access, which a super admin approves or declines. Needs `restrict_access`, and turns off with it. Leaving it out keeps the database's current value, which is `false` for a new database. Against a Devhub without temporary access it reads as null.",
				Optional:            true,
				Computed:            true,
			},
			"group": schema.StringAttribute{
				MarkdownDescription: "The group this database belongs to, used for UI grouping.",
				Optional:            true,
			},
			"slack_channel": schema.StringAttribute{
				MarkdownDescription: "The slack channel to send query request notifications to.",
				Optional:            true,
			},
			"tunnel_id": schema.StringAttribute{
				MarkdownDescription: "The id of the Tunnel Devhub uses to reach the database.",
				Optional:            true,
			},
			"ai_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the AI agent may see and query this database. Opt-in, defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			// No default, as for unredacted_runs_allowed: a static one would flip a database
			// that existed before this attribute did.
			"ai_read_only": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to let the AI agent run only statements that read data on this database. QueryDesk refuses any write before it reaches the database or asks for a review, and on PostgreSQL, MySQL, Oracle, ClickHouse, CockroachDB, TiDB, OceanBase, TimescaleDB, MariaDB, Amazon Redshift and Google AlloyDB the database refuses writes too. SQL Server, MongoDB, StarRocks and Apache Doris have no read-only transaction, so there QueryDesk's check is the only one; on MongoDB, give the AI's credentials only the `read` role. A user's own queries are not affected. Leaving it out keeps the database's current value, which is `false` for databases created before Devhub v3.0.0 and `true` for databases created since. Requires Devhub v3.0.0 or later.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"ai_max_rows": schema.Int64Attribute{
				MarkdownDescription: "The maximum number of rows a single AI query may return against this database.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(500),
			},
			"ai_timeout": schema.Int64Attribute{
				MarkdownDescription: "The number of seconds an AI query against this database may run, whichever credential it uses. A whole number of 1 or more. The AI agent cannot change it, and a credential's `timeout` has no bearing on it. Defaults to `10`.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(10),
			},
			"srv": schema.BoolAttribute{
				MarkdownDescription: "`MONGODB` only. Set to `true` to look `hostname` up as a `mongodb+srv://` name, whose SRV record lists the servers and whose TXT record may set `auth_source` and `replica_set`. It always connects with TLS. Ignored behind a `tunnel_id`, where `hostname` is dialed as it is. Defaults to `false`. Requires Devhub v3.0.0 or later.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"auth_source": schema.StringAttribute{
				MarkdownDescription: "`MONGODB` only. The database the credentials authenticate against, `admin` for most deployments. Leave unset to authenticate against `database`. Requires Devhub v3.0.0 or later.",
				Optional:            true,
			},
			"replica_set": schema.StringAttribute{
				MarkdownDescription: "`MONGODB` only. The replica set's name. A query asks `hostname` for the set's primary and runs there. Ignored behind a `tunnel_id`. Requires Devhub v3.0.0 or later.",
				Optional:            true,
			},
			// No default, as for unredacted_runs_allowed: a static one would read as drift
			// against an app that predates the setting.
			"schema_sampling": schema.BoolAttribute{
				MarkdownDescription: "`MONGODB` only. Whether each schema sync reads field names and types from up to 1,000 sampled documents per collection. Set to `false` to read them from each collection's `$jsonSchema` validator instead, so no document is read. Data protection policies are built on the fields this finds. Leaving it out keeps the database's current value, which is `true` for a new database. Requires Devhub v3.0.0 or later.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"connection_parameters": schema.ListNestedAttribute{
				MarkdownDescription: "Names and values sent to the server when a connection opens, which Postgres calls startup parameters, in this order. They apply to every credential: Test Connection and queries. Only a `POSTGRES` database sends them. A name can't be `user` or `database`. Leaving this unset, or setting it to an empty list, removes any the database has.",
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "The parameter's name, for example `pgdog.role` or `options`.",
							Required:            true,
						},
						"value": schema.StringAttribute{
							MarkdownDescription: "The parameter's value, for example `replica` or `-c pgdog.role=replica`.",
							Required:            true,
						},
					},
				},
			},
			"credential_ids": schema.MapAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "A map of credential IDs by username.",
				PlanModifiers: []planmodifier.Map{
					credentialIdsPlanModifier{},
				},
			},
			"credentials": schema.ListNestedAttribute{
				Required:            true,
				MarkdownDescription: "The credentials Devhub connects to the database with. Removing an entry from this list removes that credential and withdraws its pending queries: Devhub deletes each query that has not run, with its approvals and comments, and replies in its Slack review thread. Queries that already ran are kept.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Credential id.",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"username": schema.StringAttribute{
							MarkdownDescription: "The username to use for connecting to the database.",
							Required:            true,
						},
						"password": schema.StringAttribute{
							MarkdownDescription: "The password to use for connecting to the database. Exactly one of `password` or `password_wo` is required.",
							Optional:            true,
							Sensitive:           true,
							Validators: []validator.String{
								stringvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("password_wo")),
							},
						},
						"password_wo": schema.StringAttribute{
							MarkdownDescription: "Write-only `password`, never stored in plan or state, so it can come from an ephemeral resource such as `google_secret_manager_secret_version`. Bump `password_wo_version` to send a new value. Requires Terraform 1.11 or later.",
							Optional:            true,
							Sensitive:           true,
							WriteOnly:           true,
						},
						"password_wo_version": schema.Int64Attribute{
							MarkdownDescription: "Change this to send the current `password_wo` to Devhub. Terraform can't see a change to a write-only value, so without it a rotated password only goes out with the next change to this database.",
							Optional:            true,
							Validators: []validator.Int64{
								int64validator.AlsoRequires(path.MatchRelative().AtParent().AtName("password_wo")),
							},
						},
						"reviews_required": schema.Int64Attribute{
							MarkdownDescription: "The number of reviews required before a query can be executed.",
							Required:            true,
						},
						"default_credential": schema.BoolAttribute{
							MarkdownDescription: "Whether this is the default credential for the database.",
							Optional:            true,
							Computed:            true,
							Default:             booldefault.StaticBool(false),
						},
						"ai_allowed": schema.BoolAttribute{
							MarkdownDescription: "Whether the AI agent is permitted to connect with this credential. Defaults to `false`.",
							Optional:            true,
							Computed:            true,
							Default:             booldefault.StaticBool(false),
						},
						"timeout": schema.Int64Attribute{
							MarkdownDescription: "The longest, in seconds, a user's query using this credential may run. Unset means no cap for users. AI queries do not use it and run at the database's `ai_timeout`.",
							Optional:            true,
						},
					},
				},
			},
		},
	}
}

// hydrateModelFromDatabase maps the server-returned database onto the model,
// overwriting every server-owned attribute (including the AI configuration and
// per-credential fields) so Terraform state reflects the API response. Fields the
// API never returns (credential passwords, TLS material) are left untouched on the
// model, so they must already be populated (e.g. from the plan) before calling.
func hydrateModelFromDatabase(model *databaseResourceModel, database *devhub.Database) {
	model.Id = types.StringValue(database.Id)
	model.Name = types.StringValue(database.Name)
	model.Adapter = types.StringValue(strings.ToUpper(database.Adapter))
	model.Hostname = types.StringValue(database.Hostname)
	model.Database = types.StringValue(database.Database)
	model.Ssl = types.BoolValue(database.Ssl)
	model.VerifyServerHostname = types.BoolValue(database.VerifyServerHostname)
	model.HostingProvider = types.StringPointerValue(database.HostingProvider)
	model.BundledCa = types.StringPointerValue(database.BundledCa)
	model.RestrictAccess = types.BoolValue(database.RestrictAccess)
	model.ReviewBypassAllowed = types.BoolValue(database.ReviewBypassAllowed)
	model.AiEnabled = types.BoolValue(database.AiEnabled)
	model.AiMaxRows = types.Int64Value(database.AiMaxRows)
	model.AiTimeout = types.Int64Value(database.AiTimeout)

	// an app that predates the setting returns nothing for it
	model.UnredactedRunsAllowed = types.BoolNull()
	if database.UnredactedRunsAllowed != nil {
		model.UnredactedRunsAllowed = types.BoolValue(*database.UnredactedRunsAllowed)
	}

	model.AccessRequestsAllowed = types.BoolNull()
	if database.AccessRequestsAllowed != nil {
		model.AccessRequestsAllowed = types.BoolValue(*database.AccessRequestsAllowed)
	}

	model.AiReadOnly = types.BoolNull()
	if database.AiReadOnly != nil {
		model.AiReadOnly = types.BoolValue(*database.AiReadOnly)
	}

	model.Srv = types.BoolValue(database.Srv)

	model.SchemaSampling = types.BoolNull()
	if database.SchemaSampling != nil {
		model.SchemaSampling = types.BoolValue(*database.SchemaSampling)
	}

	model.Port = types.Int64Null()
	model.Group = types.StringNull()
	model.SlackChannel = types.StringNull()
	model.TunnelId = types.StringNull()
	model.AuthSource = types.StringNull()
	model.ReplicaSet = types.StringNull()

	if database.AuthSource != "" {
		model.AuthSource = types.StringValue(database.AuthSource)
	}

	if database.ReplicaSet != "" {
		model.ReplicaSet = types.StringValue(database.ReplicaSet)
	}

	if database.Port != nil {
		model.Port = types.Int64Value(*database.Port)
	}

	if database.Group != "" {
		model.Group = types.StringValue(database.Group)
	}

	if database.SlackChannel != "" {
		model.SlackChannel = types.StringValue(database.SlackChannel)
	}

	if database.TunnelId != "" {
		model.TunnelId = types.StringValue(database.TunnelId)
	}

	if model.Credentials == nil || len(model.Credentials) != len(database.Credentials) {
		model.Credentials = make([]databaseCredentialModel, len(database.Credentials))
	}

	credentialIds := make(map[string]attr.Value)

	for index, credential := range database.Credentials {
		model.Credentials[index].Id = types.StringValue(credential.Id)
		model.Credentials[index].Username = types.StringValue(credential.Username)
		model.Credentials[index].ReviewsRequired = types.Int64Value(int64(credential.ReviewsRequired))
		model.Credentials[index].DefaultCredential = types.BoolValue(credential.DefaultCredential)
		model.Credentials[index].AiAllowed = types.BoolValue(credential.AiAllowed)

		model.Credentials[index].Timeout = types.Int64Null()

		if credential.Timeout != nil {
			model.Credentials[index].Timeout = types.Int64Value(*credential.Timeout)
		}

		credentialIds[credential.Username] = types.StringValue(credential.Id)
	}

	model.CredentialIds = types.MapValueMust(types.StringType, credentialIds)

	// A database with none reads back as an empty list. The model keeps whichever of
	// unset and `[]` the configuration has, so neither shows a change on the next plan.
	if len(database.ConnectionParameters) > 0 || model.ConnectionParameters != nil {
		model.ConnectionParameters = make([]connectionParameterModel, len(database.ConnectionParameters))
	}

	for index, parameter := range database.ConnectionParameters {
		model.ConnectionParameters[index].Name = types.StringValue(parameter.Name)
		model.ConnectionParameters[index].Value = types.StringValue(parameter.Value)
	}
}

func connectionParametersFromModel(model []connectionParameterModel) []devhub.ConnectionParameter {
	parameters := make([]devhub.ConnectionParameter, 0, len(model))

	for _, parameter := range model {
		parameters = append(parameters, devhub.ConnectionParameter{
			Name:  parameter.Name.ValueString(),
			Value: parameter.Value.ValueString(),
		})
	}

	return parameters
}

// writeOnlyOr is the write-only value when the config sets one, else the plain one.
func writeOnlyOr(plain types.String, writeOnly types.String) string {
	if !writeOnly.IsNull() && !writeOnly.IsUnknown() {
		return writeOnly.ValueString()
	}

	return plain.ValueString()
}

// stringFromConfig is the value the configuration sets for attribute, or nil when it
// sets none, for the same reason as boolFromConfig.
func stringFromConfig(ctx context.Context, config tfsdk.Config, attribute string, diags *diag.Diagnostics) *string {
	var configured types.String
	diags.Append(config.GetAttribute(ctx, path.Root(attribute), &configured)...)

	if configured.IsNull() || configured.IsUnknown() {
		return nil
	}

	value := configured.ValueString()
	return &value
}

// useStateUnlessAddressChanges plans hosting_provider as it is in state while hostname and
// adapter stay the same. Either changing can bring Devhub to recognize another provider,
// so then it is left unknown until the apply.
type useStateUnlessAddressChanges struct{}

func (m useStateUnlessAddressChanges) Description(_ context.Context) string {
	return "Keeps the prior state's value unless hostname or adapter changes."
}

func (m useStateUnlessAddressChanges) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useStateUnlessAddressChanges) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}

	for _, attribute := range []string{"hostname", "adapter"} {
		var planned, prior types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attribute), &planned)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(attribute), &prior)...)

		if !planned.Equal(prior) {
			return
		}
	}

	resp.PlanValue = req.StateValue
}

// writeOnlyByKey maps each config list item's key to its write-only value. A
// plan item is matched by key, not index: under ignore_changes the plan keeps
// the state's list, which can differ from the config's.
func writeOnlyByKey[T any](items []T, pair func(T) (key types.String, writeOnly types.String)) map[string]types.String {
	values := make(map[string]types.String, len(items))
	for _, item := range items {
		key, writeOnly := pair(item)
		values[key.ValueString()] = writeOnly
	}

	return values
}

// writeOnlyItem is writeOnlyOr for a list item, nil when the config doesn't
// have the item and the state holds no plain value, so the API keeps the stored one.
func writeOnlyItem(plain types.String, writeOnlys map[string]types.String, key types.String) *string {
	writeOnly, configured := writeOnlys[key.ValueString()]
	if !configured && plain.IsNull() {
		return nil
	}

	value := writeOnlyOr(plain, writeOnly)
	return &value
}

// boolFromConfig is the value the configuration sets for attribute, or nil when it
// sets none. The plan can't answer that. With the attribute omitted it holds the
// state's value, and sending that back would be the provider deciding the setting.
// ValidateConfig refuses requests on a database open to all before any call, as the server would.
func (r *databaseResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data databaseResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// restrict_access defaults to true, so only one set to false refuses requests
	restrictOff := !data.RestrictAccess.IsNull() && !data.RestrictAccess.IsUnknown() && !data.RestrictAccess.ValueBool()

	if !data.AccessRequestsAllowed.IsUnknown() && data.AccessRequestsAllowed.ValueBool() && restrictOff {
		resp.Diagnostics.AddAttributeError(
			path.Root("access_requests_allowed"),
			"Needs restrict_access",
			"access_requests_allowed can only be true when restrict_access is true.",
		)
	}
}

func boolFromConfig(ctx context.Context, config tfsdk.Config, attribute string, diags *diag.Diagnostics) *bool {
	var configured types.Bool
	diags.Append(config.GetAttribute(ctx, path.Root(attribute), &configured)...)

	if configured.IsNull() || configured.IsUnknown() {
		return nil
	}

	value := configured.ValueBool()
	return &value
}

func (r *databaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan databaseResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unredactedRunsAllowed := boolFromConfig(ctx, req.Config, "unredacted_runs_allowed", &resp.Diagnostics)
	accessRequestsAllowed := boolFromConfig(ctx, req.Config, "access_requests_allowed", &resp.Diagnostics)
	aiReadOnly := boolFromConfig(ctx, req.Config, "ai_read_only", &resp.Diagnostics)
	hostingProvider := stringFromConfig(ctx, req.Config, "hosting_provider", &resp.Diagnostics)
	bundledCa := stringFromConfig(ctx, req.Config, "bundled_ca", &resp.Diagnostics)
	schemaSampling := boolFromConfig(ctx, req.Config, "schema_sampling", &resp.Diagnostics)

	// write-only values are null in the plan, only the config has them
	var config databaseResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	passwordWos := writeOnlyByKey(config.Credentials, func(credential databaseCredentialModel) (types.String, types.String) {
		return credential.Username, credential.PasswordWo
	})

	var credentials []devhub.DatabaseCredential
	for _, credential := range plan.Credentials {
		var timeout *int64
		if !credential.Timeout.IsNull() {
			timeoutValue := credential.Timeout.ValueInt64()
			timeout = &timeoutValue
		}

		credentials = append(credentials, devhub.DatabaseCredential{
			Username:          credential.Username.ValueString(),
			Password:          writeOnlyItem(credential.Password, passwordWos, credential.Username),
			ReviewsRequired:   int(credential.ReviewsRequired.ValueInt64()),
			DefaultCredential: credential.DefaultCredential.ValueBool(),
			AiAllowed:         credential.AiAllowed.ValueBool(),
			Timeout:           timeout,
		})
	}

	var port *int64
	if !plan.Port.IsNull() {
		portValue := plan.Port.ValueInt64()
		port = &portValue
	}

	input := devhub.Database{
		Name:                  plan.Name.ValueString(),
		Adapter:               strings.ToLower(plan.Adapter.ValueString()),
		Hostname:              plan.Hostname.ValueString(),
		Port:                  port,
		Database:              plan.Database.ValueString(),
		Ssl:                   plan.Ssl.ValueBool(),
		Cacertfile:            plan.Cacertfile.ValueString(),
		Keyfile:               writeOnlyOr(plan.Keyfile, config.KeyfileWo),
		Certfile:              plan.Certfile.ValueString(),
		VerifyServerHostname:  plan.VerifyServerHostname.ValueBool(),
		HostingProvider:       hostingProvider,
		BundledCa:             bundledCa,
		RestrictAccess:        plan.RestrictAccess.ValueBool(),
		ReviewBypassAllowed:   plan.ReviewBypassAllowed.ValueBool(),
		UnredactedRunsAllowed: unredactedRunsAllowed,
		AccessRequestsAllowed: accessRequestsAllowed,
		Group:                 plan.Group.ValueString(),
		SlackChannel:          plan.SlackChannel.ValueString(),
		TunnelId:              plan.TunnelId.ValueString(),
		AiEnabled:             plan.AiEnabled.ValueBool(),
		AiReadOnly:            aiReadOnly,
		AiMaxRows:             plan.AiMaxRows.ValueInt64(),
		AiTimeout:             plan.AiTimeout.ValueInt64(),
		Srv:                   plan.Srv.ValueBool(),
		AuthSource:            plan.AuthSource.ValueString(),
		ReplicaSet:            plan.ReplicaSet.ValueString(),
		SchemaSampling:        schemaSampling,
		Credentials:           credentials,
		ConnectionParameters:  connectionParametersFromModel(plan.ConnectionParameters),
	}

	database, err := r.client.CreateDatabase(input)

	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating database",
			"Could not create database, unexpected error: "+err.Error(),
		)
		return
	}

	hydrateModelFromDatabase(&plan, database)

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *databaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state databaseResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	database, err := r.client.GetDatabase(state.Id.ValueString())

	if err != nil && err.Error() == "not found" {
		resp.State.RemoveResource(ctx)
		return
	}

	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Database",
			"Could not read Database "+state.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	hydrateModelFromDatabase(&state, database)

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *databaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Retrieve values from plan
	var plan databaseResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unredactedRunsAllowed := boolFromConfig(ctx, req.Config, "unredacted_runs_allowed", &resp.Diagnostics)
	accessRequestsAllowed := boolFromConfig(ctx, req.Config, "access_requests_allowed", &resp.Diagnostics)
	aiReadOnly := boolFromConfig(ctx, req.Config, "ai_read_only", &resp.Diagnostics)
	hostingProvider := stringFromConfig(ctx, req.Config, "hosting_provider", &resp.Diagnostics)
	bundledCa := stringFromConfig(ctx, req.Config, "bundled_ca", &resp.Diagnostics)
	schemaSampling := boolFromConfig(ctx, req.Config, "schema_sampling", &resp.Diagnostics)

	// write-only values are null in the plan, only the config has them
	var config databaseResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	passwordWos := writeOnlyByKey(config.Credentials, func(credential databaseCredentialModel) (types.String, types.String) {
		return credential.Username, credential.PasswordWo
	})

	var credentials []devhub.DatabaseCredential
	for _, credential := range plan.Credentials {
		var timeout *int64
		if !credential.Timeout.IsNull() {
			timeoutValue := credential.Timeout.ValueInt64()
			timeout = &timeoutValue
		}

		credentials = append(credentials, devhub.DatabaseCredential{
			Id:                credential.Id.ValueString(),
			Username:          credential.Username.ValueString(),
			Password:          writeOnlyItem(credential.Password, passwordWos, credential.Username),
			ReviewsRequired:   int(credential.ReviewsRequired.ValueInt64()),
			DefaultCredential: credential.DefaultCredential.ValueBool(),
			AiAllowed:         credential.AiAllowed.ValueBool(),
			Timeout:           timeout,
		})
	}

	var port *int64
	if !plan.Port.IsNull() {
		portValue := plan.Port.ValueInt64()
		port = &portValue
	}

	input := devhub.Database{
		Name:                  plan.Name.ValueString(),
		Adapter:               strings.ToLower(plan.Adapter.ValueString()),
		Hostname:              plan.Hostname.ValueString(),
		Port:                  port,
		Database:              plan.Database.ValueString(),
		Ssl:                   plan.Ssl.ValueBool(),
		Cacertfile:            plan.Cacertfile.ValueString(),
		Keyfile:               writeOnlyOr(plan.Keyfile, config.KeyfileWo),
		Certfile:              plan.Certfile.ValueString(),
		VerifyServerHostname:  plan.VerifyServerHostname.ValueBool(),
		HostingProvider:       hostingProvider,
		BundledCa:             bundledCa,
		RestrictAccess:        plan.RestrictAccess.ValueBool(),
		ReviewBypassAllowed:   plan.ReviewBypassAllowed.ValueBool(),
		UnredactedRunsAllowed: unredactedRunsAllowed,
		AccessRequestsAllowed: accessRequestsAllowed,
		Group:                 plan.Group.ValueString(),
		SlackChannel:          plan.SlackChannel.ValueString(),
		TunnelId:              plan.TunnelId.ValueString(),
		AiEnabled:             plan.AiEnabled.ValueBool(),
		AiReadOnly:            aiReadOnly,
		AiMaxRows:             plan.AiMaxRows.ValueInt64(),
		AiTimeout:             plan.AiTimeout.ValueInt64(),
		Srv:                   plan.Srv.ValueBool(),
		AuthSource:            plan.AuthSource.ValueString(),
		ReplicaSet:            plan.ReplicaSet.ValueString(),
		SchemaSampling:        schemaSampling,
		Credentials:           credentials,
		ConnectionParameters:  connectionParametersFromModel(plan.ConnectionParameters),
	}

	// Update existing order
	database, err := r.client.UpdateDatabase(plan.Id.ValueString(), input)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Database",
			"Could not update database, unexpected error: "+err.Error(),
		)
		return
	}

	hydrateModelFromDatabase(&plan, database)

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *databaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Retrieve values from state
	var state databaseResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteDatabase(state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error deleting database",
			"Could not delete database, unexpected error: "+err.Error(),
		)
		return
	}
}

func (r *databaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*devhub.Client)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

func (r *databaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// credentialIdsPlanModifier keeps credential_ids from state only while the credential
// usernames are unchanged. Adding, removing or renaming a credential changes the map's keys,
// so it is left unknown and set from the apply.
type credentialIdsPlanModifier struct{}

func (m credentialIdsPlanModifier) Description(_ context.Context) string {
	return "Uses the prior state while the credential usernames are unchanged."
}

func (m credentialIdsPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m credentialIdsPlanModifier) PlanModifyMap(ctx context.Context, req planmodifier.MapRequest, resp *planmodifier.MapResponse) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}

	var credentials []databaseCredentialModel
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("credentials"), &credentials)...)
	if resp.Diagnostics.HasError() {
		return
	}

	stateIds := req.StateValue.Elements()
	if len(credentials) != len(stateIds) {
		return
	}

	for _, credential := range credentials {
		if credential.Username.IsUnknown() {
			return
		}

		if _, ok := stateIds[credential.Username.ValueString()]; !ok {
			return
		}
	}

	resp.PlanValue = req.StateValue
}
