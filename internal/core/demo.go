package core

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The sandbox runs the same SQL queries, API and queue as a live workspace.
// The instance marker, loopback requirement and dial guard prevent real sends.
func (s *Server) seedDemo(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(90987003)"); err != nil {
			return err
		}
		var fresh bool
		if err := tx.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM users)").Scan(&fresh); err != nil || !fresh {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO users(id,email,name,role,password) VALUES('demo-admin','demo@example.net','林晓','admin',$1)`, digest(randomToken())); err != nil {
			return err
		}
		cfg := defaults()
		cfg.Name = "Northwind"
		cfg.BudgetUSD = 120
		cfg.Timezone = "Asia/Shanghai"
		if _, err := tx.Exec(ctx, "UPDATE instance SET settings=$1", cfg); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO domains(name,records,checked_at)
   SELECT d,'{"spf":"present","dkim":"present","dmarc":"present"}'::jsonb,now() FROM unnest(ARRAY['shop.example','auth.example','ops.example']) AS d`); err != nil {
			return err
		}
		for i, name := range []string{"Storefront", "Identity", "Operations"} {
			key := []string{"shop", "auth", "ops"}[i]
			if _, err := tx.Exec(ctx, `INSERT INTO apps(id,name,domains,per_day,priority,smtp_hash,api_hash) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
				"app_"+key, name, []string{key + ".example"}, []int{25000, 40000, 12000}[i], []int{1, 2, 0}[i], digest(randomToken()), digest(randomToken())); err != nil {
				return err
			}
		}
		now := time.Now()
		for i, name := range []string{"Amazon SES", "Resend", "Mailgun", "Postmark"} {
			cfg := ProviderConfig{Host: []string{"email-smtp.us-east-1.amazonaws.com", "smtp.resend.com", "smtp.mailgun.org", "smtp.postmarkapp.com"}[i], Port: 587, TLS: "starttls", Priority: (i + 1) * 10, Domains: []string{}, PerMinute: 600, PerMonth: []int{100000, 50000, 30000, 20000}[i], Concurrency: 12, Timezone: "UTC", ResetDay: 1, CostMicros: []int{100, 400, 350, 600}[i], UTF8: true}
			key := fmt.Sprintf("prov_%d", i)
			if _, err := tx.Exec(ctx, "INSERT INTO providers(id,name,config,latency_ms) VALUES($1,$2,$3,$4)", key, name, cfg, []int{82, 108, 136, 94}[i]); err != nil {
				return err
			}
			day, month := (Provider{Config: cfg}).windows(now)
			if _, err := tx.Exec(ctx, `INSERT INTO quota_totals(provider_id,bucket,starts_at,used) VALUES($1,'month',$2,$3),($1,'day',$4,$5)`, key, month, []int{62410, 18720, 24600, 4230}[i], day, []int{6740, 4200, 1720, 620}[i]); err != nil {
				return err
			}
		}
		rules := []Rule{
			{Name: "Verification", AppID: "app_auth", TTL: 300, Strategy: "priority", Targets: []Target{{"prov_0", 1}, {"prov_1", 1}, {"prov_3", 1}}},
			{Name: "Orders", AppID: "app_shop", TTL: 86400, Strategy: "weighted", Targets: []Target{{"prov_1", 55}, {"prov_0", 30}, {"prov_2", 15}}},
			{Name: "Default", TTL: 86400, Strategy: "cost", Targets: []Target{}},
		}
		if _, err := tx.Exec(ctx, `INSERT INTO versions(rules,note,actor) VALUES($1,'Northwind','demo@example.net')`, rules); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TEMP TABLE demo_events ON COMMIT DROP AS
   WITH hours AS (
    SELECT n, CASE WHEN n < 24 THEN (ARRAY[760,689,815,634,710,692,553,483,518,431,378,236,287,228,186,270,340,316,357,517,419,592,589,630])[n+1]
      WHEN n<48 THEN 430+floor(70*sin(n))::int ELSE 50+floor(15*sin(n))::int END AS amount
    FROM generate_series(0,719) AS n
   ), samples AS (
    SELECT row_number() OVER (ORDER BY n,k) AS idx,now()-((n::float+k::float/amount)*interval '1 hour') AS sent
    FROM hours CROSS JOIN LATERAL generate_series(1,amount) AS k
   )
   SELECT *,gen_random_uuid()::text AS mid,gen_random_uuid()::text AS did,
    CASE WHEN idx%9<4 THEN 'app_auth' WHEN idx%9<8 THEN 'app_shop' ELSE 'app_ops' END AS app_id,
    CASE WHEN idx%9<4 THEN 'prov_0' WHEN idx%9=8 THEN 'prov_3' WHEN idx%9=7 THEN 'prov_2' ELSE 'prov_1' END AS provider,
    CASE WHEN idx IN(4,740) THEN 'unknown' WHEN idx IN (3,14,24,28,37,39,47,56,58,60,64,67) THEN 'waiting'
     WHEN idx%457=0 THEN 'dead' WHEN idx%163=0 THEN 'bounced' WHEN idx%4=0 THEN 'accepted' ELSE 'delivered' END AS status
    FROM samples;
    INSERT INTO messages(id,app_id,source,sender,header_domain,size_bytes,utf8,version,rule,created_at,expires_at)
    SELECT mid,app_id,CASE WHEN idx%4=0 THEN 'api' ELSE 'smtp' END,'notify@'||substr(app_id,5)||'.example',substr(app_id,5)||'.example',
      1830+idx%5200,false,2,(SELECT rules FROM versions WHERE version=2)->(CASE app_id WHEN 'app_auth' THEN 0 WHEN 'app_shop' THEN 1 ELSE 2 END),sent,
      sent+CASE WHEN app_id='app_auth' THEN interval '5 minutes' ELSE interval '24 hours' END FROM demo_events;
    INSERT INTO deliveries(id,message_id,recipient,status,reason,provider_id,attempts,latency_ms,cost_micros,created_at,updated_at,accepted_at,next_at)
    SELECT did,mid,(ARRAY['amelia','chen','daniel','marco','lucas','olivia','yuki','grace','james'])[(idx%9+1)::int]||idx||'@example.net',status,
     CASE status WHEN 'dead' THEN 'recipient' WHEN 'waiting' THEN 'concurrency' WHEN 'bounced' THEN 'receipt' ELSE 'reply' END,
     CASE WHEN status!='waiting' THEN provider END,CASE WHEN status='waiting' THEN 0 ELSE 1 END,62+idx%126,
     CASE provider WHEN 'prov_0' THEN 100 WHEN 'prov_1' THEN 400 WHEN 'prov_2' THEN 350 ELSE 600 END,sent,sent+interval '120 milliseconds',
     CASE WHEN status IN('delivered','accepted','bounced') THEN sent+interval '120 milliseconds' END,
     CASE WHEN status='waiting' THEN now()+interval '5 minutes' ELSE sent END FROM demo_events;
    INSERT INTO events(delivery_id,kind,created_at) SELECT did,'queued',sent FROM demo_events;
    INSERT INTO events(delivery_id,kind,provider_id,created_at) SELECT did,'attempt',provider,sent+interval '12 milliseconds' FROM demo_events WHERE status!='waiting';
    INSERT INTO events(delivery_id,kind,provider_id,detail,smtp_code,created_at)
     SELECT did,CASE WHEN status IN ('delivered','bounced') THEN 'accepted' ELSE status END,CASE WHEN status!='waiting' THEN provider END,
     CASE status WHEN 'waiting' THEN 'concurrency' WHEN 'dead' THEN 'recipient' ELSE 'reply' END,
     CASE WHEN status IN ('delivered','accepted','bounced') THEN 250 WHEN status='dead' THEN 550 ELSE 0 END,sent+interval '110 milliseconds' FROM demo_events;
    INSERT INTO events(delivery_id,kind,provider_id,detail,created_at)
     SELECT did,status,provider,'receipt',sent+interval '120 milliseconds' FROM demo_events WHERE status IN ('delivered','bounced');
    INSERT INTO suppressions(address,reason) SELECT recipient,'bounced' FROM deliveries WHERE status='bounced' LIMIT 5;`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT message_id FROM deliveries WHERE status IN ('waiting','unknown')`)
		if err != nil {
			return err
		}
		mids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, mid := range mids {
			if _, err := tx.Exec(ctx, "INSERT INTO bodies(message_id,mime) VALUES($1,$2)", mid, s.seal("body:"+mid, []byte("From: demo@shop.example\r\nTo: user@example.net\r\nSubject: MailHelm sandbox\r\n\r\nDemo message\r\n"))); err != nil {
				return err
			}
		}
		if err := alert(ctx, tx, "unknown", "app_shop"); err != nil {
			return err
		}
		if err := alert(ctx, tx, "bounced", "app_auth"); err != nil {
			return err
		}
		return audit(ctx, tx, "demo@example.net", "rules.publish", "2")
	})
}
