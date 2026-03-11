package configui

import (
	"bytes"
	"html/template"
	"net/http"
	"strings"
)

type Config struct {
	ClientLocalPeer    string
	RemotePeer         string
	Rendezvous         string
	SocksListen        string
	ClientUDPListen    string
	ResponderUDPListen string
	ClientDHTListen    string
	ResponderDHTListen string
	FeishuAppID        string
	FeishuAppSecret    string
	FeishuAppToken     string
	FeishuTableID      string
}

type Page struct {
	Config           Config
	SignalMode       string
	ResponderCommand string
	SocksCommand     string
}

func DefaultConfig() Config {
	return Config{
		ClientLocalPeer:    "peer-a",
		RemotePeer:         "peer-b",
		Rendezvous:         "peer-a:peer-b",
		SocksListen:        "127.0.0.1:1080",
		ClientUDPListen:    "0.0.0.0:43100",
		ResponderUDPListen: "0.0.0.0:43101",
		ClientDHTListen:    ":0",
		ResponderDHTListen: ":0",
	}
}

func BuildPage(cfg Config) Page {
	cfg = cfg.normalize()
	return Page{
		Config:           cfg,
		SignalMode:       signalMode(cfg),
		ResponderCommand: buildResponderCommand(cfg),
		SocksCommand:     buildSocksCommand(cfg),
	}
}

func NewHandler() http.Handler {
	tmpl := template.Must(template.New("config-ui").Parse(pageTemplate))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := BuildPage(readConfig(r))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = tmpl.Execute(w, page)
	})
}

func readConfig(r *http.Request) Config {
	q := r.URL.Query()
	return Config{
		ClientLocalPeer:    q.Get("client_local_peer"),
		RemotePeer:         q.Get("remote_peer"),
		Rendezvous:         q.Get("rendezvous"),
		SocksListen:        q.Get("socks_listen"),
		ClientUDPListen:    q.Get("client_udp_listen"),
		ResponderUDPListen: q.Get("responder_udp_listen"),
		ClientDHTListen:    q.Get("client_dht_listen"),
		ResponderDHTListen: q.Get("responder_dht_listen"),
		FeishuAppID:        q.Get("feishu_app_id"),
		FeishuAppSecret:    q.Get("feishu_app_secret"),
		FeishuAppToken:     q.Get("feishu_app_token"),
		FeishuTableID:      q.Get("feishu_table_id"),
	}
}

func (c Config) normalize() Config {
	defaults := DefaultConfig()
	if c.ClientLocalPeer == "" {
		c.ClientLocalPeer = defaults.ClientLocalPeer
	}
	if c.RemotePeer == "" {
		c.RemotePeer = defaults.RemotePeer
	}
	if c.Rendezvous == "" {
		c.Rendezvous = defaults.Rendezvous
	}
	if c.SocksListen == "" {
		c.SocksListen = defaults.SocksListen
	}
	if c.ClientUDPListen == "" {
		c.ClientUDPListen = defaults.ClientUDPListen
	}
	if c.ResponderUDPListen == "" {
		c.ResponderUDPListen = defaults.ResponderUDPListen
	}
	if c.ClientDHTListen == "" {
		c.ClientDHTListen = defaults.ClientDHTListen
	}
	if c.ResponderDHTListen == "" {
		c.ResponderDHTListen = defaults.ResponderDHTListen
	}
	return c
}

func signalMode(cfg Config) string {
	if cfg.FeishuAppID != "" && cfg.FeishuAppSecret != "" && cfg.FeishuAppToken != "" && cfg.FeishuTableID != "" {
		return "Feishu Bitable + DHT"
	}
	return "DHT-only"
}

func buildResponderCommand(cfg Config) string {
	var lines []string
	lines = append(lines, envLines(cfg)...)
	lines = append(lines,
		"go run ./cmd/golinkplexd `",
		"  -local-peer "+cfg.RemotePeer+" `",
		"  -remote-peer "+cfg.ClientLocalPeer+" `",
		"  -rendezvous "+cfg.Rendezvous+" `",
		"  -udp-listen "+cfg.ResponderUDPListen+" `",
		"  -dht-listen "+cfg.ResponderDHTListen,
	)
	return strings.Join(lines, "\n")
}

func buildSocksCommand(cfg Config) string {
	var lines []string
	lines = append(lines, envLines(cfg)...)
	lines = append(lines,
		"go run ./cmd/golinkplex-socksd `",
		"  -listen "+cfg.SocksListen+" `",
		"  -peer "+cfg.RemotePeer+" `",
		"  -local-peer "+cfg.ClientLocalPeer+" `",
		"  -rendezvous "+cfg.Rendezvous+" `",
		"  -udp-listen "+cfg.ClientUDPListen+" `",
		"  -dht-listen "+cfg.ClientDHTListen,
	)
	return strings.Join(lines, "\n")
}

func envLines(cfg Config) []string {
	pairs := [][2]string{
		{"GOLINKPLEX_FEISHU_APP_ID", cfg.FeishuAppID},
		{"GOLINKPLEX_FEISHU_APP_SECRET", cfg.FeishuAppSecret},
		{"GOLINKPLEX_FEISHU_APP_TOKEN", cfg.FeishuAppToken},
		{"GOLINKPLEX_FEISHU_TABLE_ID", cfg.FeishuTableID},
	}
	lines := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		if pair[1] == "" {
			continue
		}
		lines = append(lines, "$env:"+pair[0]+"=\""+pair[1]+"\"")
	}
	return lines
}

const pageTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Go-LinkPlex Quick Config</title>
  <style>
    :root {
      --bg: #f4efe4;
      --panel: #fffaf0;
      --ink: #182028;
      --muted: #5d6b78;
      --line: #d6c8ab;
      --accent: #c75c2a;
      --accent-2: #1e6f5c;
      --code: #1b1f23;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: "Segoe UI", "PingFang SC", sans-serif;
      color: var(--ink);
      background:
        radial-gradient(circle at top left, rgba(199,92,42,.15), transparent 34%),
        radial-gradient(circle at bottom right, rgba(30,111,92,.14), transparent 28%),
        var(--bg);
    }
    .shell {
      max-width: 1180px;
      margin: 0 auto;
      padding: 28px 18px 40px;
    }
    .hero {
      padding: 24px;
      border: 1px solid var(--line);
      border-radius: 18px;
      background: linear-gradient(135deg, rgba(255,250,240,.96), rgba(245,236,214,.92));
    }
    h1 { margin: 0 0 8px; font-size: 34px; }
    .lead { margin: 0; color: var(--muted); }
    .grid {
      display: grid;
      grid-template-columns: 1.1fr .9fr;
      gap: 18px;
      margin-top: 18px;
    }
    .panel {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 18px;
      padding: 18px;
    }
    .stats {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 12px;
      margin-top: 14px;
    }
    .stat {
      padding: 14px;
      border-radius: 14px;
      background: rgba(255,255,255,.7);
      border: 1px solid var(--line);
    }
    .label { font-size: 12px; text-transform: uppercase; letter-spacing: .08em; color: var(--muted); }
    .value { margin-top: 6px; font-size: 18px; font-weight: 700; }
    form {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 12px;
    }
    label { display: block; font-size: 13px; color: var(--muted); margin-bottom: 6px; }
    input {
      width: 100%;
      padding: 11px 12px;
      border-radius: 10px;
      border: 1px solid var(--line);
      background: white;
    }
    .full { grid-column: 1 / -1; }
    button {
      margin-top: 8px;
      padding: 12px 16px;
      border: 0;
      border-radius: 999px;
      background: var(--accent);
      color: white;
      font-weight: 700;
      cursor: pointer;
    }
    pre {
      margin: 0;
      padding: 16px;
      border-radius: 14px;
      background: var(--code);
      color: #f7f4ea;
      overflow: auto;
      white-space: pre-wrap;
      word-break: break-word;
    }
    .hint { color: var(--muted); font-size: 13px; }
    @media (max-width: 900px) {
      .grid, form, .stats { grid-template-columns: 1fr; }
    }
  </style>
</head>
<body>
  <div class="shell">
    <section class="hero">
      <h1>Go-LinkPlex Quick Config</h1>
      <p class="lead">填一遍关键参数，页面会帮你生成 responder 和 SOCKS5 两端启动命令。当前页面只做配置与显示，不负责启动/停止进程。</p>
      <div class="stats">
        <div class="stat">
          <div class="label">Signal Mode</div>
          <div class="value">{{.SignalMode}}</div>
        </div>
        <div class="stat">
          <div class="label">Rendezvous</div>
          <div class="value">{{.Config.Rendezvous}}</div>
        </div>
      </div>
    </section>
    <div class="grid">
      <section class="panel">
        <h2>配置</h2>
        <p class="hint">飞书字段留空时，将自动按 DHT-only 模式生成命令。</p>
        <form method="get" action="/">
          <div>
            <label for="client_local_peer">客户端 Local Peer</label>
            <input id="client_local_peer" name="client_local_peer" value="{{.Config.ClientLocalPeer}}">
          </div>
          <div>
            <label for="remote_peer">远端 Peer</label>
            <input id="remote_peer" name="remote_peer" value="{{.Config.RemotePeer}}">
          </div>
          <div class="full">
            <label for="rendezvous">Rendezvous</label>
            <input id="rendezvous" name="rendezvous" value="{{.Config.Rendezvous}}">
          </div>
          <div>
            <label for="socks_listen">SOCKS5 Listen</label>
            <input id="socks_listen" name="socks_listen" value="{{.Config.SocksListen}}">
          </div>
          <div>
            <label for="client_udp_listen">客户端 UDP Listen</label>
            <input id="client_udp_listen" name="client_udp_listen" value="{{.Config.ClientUDPListen}}">
          </div>
          <div>
            <label for="responder_udp_listen">Responder UDP Listen</label>
            <input id="responder_udp_listen" name="responder_udp_listen" value="{{.Config.ResponderUDPListen}}">
          </div>
          <div>
            <label for="client_dht_listen">客户端 DHT Listen</label>
            <input id="client_dht_listen" name="client_dht_listen" value="{{.Config.ClientDHTListen}}">
          </div>
          <div>
            <label for="responder_dht_listen">Responder DHT Listen</label>
            <input id="responder_dht_listen" name="responder_dht_listen" value="{{.Config.ResponderDHTListen}}">
          </div>
          <div>
            <label for="feishu_app_id">Feishu App ID</label>
            <input id="feishu_app_id" name="feishu_app_id" value="{{.Config.FeishuAppID}}">
          </div>
          <div>
            <label for="feishu_app_secret">Feishu App Secret</label>
            <input id="feishu_app_secret" name="feishu_app_secret" value="{{.Config.FeishuAppSecret}}">
          </div>
          <div>
            <label for="feishu_app_token">Feishu App Token</label>
            <input id="feishu_app_token" name="feishu_app_token" value="{{.Config.FeishuAppToken}}">
          </div>
          <div>
            <label for="feishu_table_id">Feishu Table ID</label>
            <input id="feishu_table_id" name="feishu_table_id" value="{{.Config.FeishuTableID}}">
          </div>
          <div class="full">
            <button type="submit">生成命令</button>
          </div>
        </form>
      </section>
      <section class="panel">
        <h2>Responder 启动命令</h2>
        <pre>{{.ResponderCommand}}</pre>
        <h2 style="margin-top:18px;">SOCKS5 启动命令</h2>
        <pre>{{.SocksCommand}}</pre>
      </section>
    </div>
  </div>
</body>
</html>`

func RenderHTML(page Page) (string, error) {
	tmpl := template.Must(template.New("config-ui-render").Parse(pageTemplate))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, page); err != nil {
		return "", err
	}
	return buf.String(), nil
}
