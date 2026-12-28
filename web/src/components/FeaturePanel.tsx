import {
  GIT_COMMITS,
  INVOICE_ROWS,
  MEDIA_AUDIO_BARS,
  MEDIA_WAVEFORM_BARS,
  type CarouselFeature,
  type FeatureKind,
} from "@/data/features";

function FeatureContent({ kind }: { kind: FeatureKind }) {
  switch (kind) {
    case "agents":
      return (
        <>
          <div className="mini-message user">Build an invoice approval portal.</div>
          <div className="mini-message agent">
            I will model the data, approval logic and interface.
          </div>
          <div className="mini-message agent">3 tasks ready</div>
          <span className="mini-action">Approve &amp; build</span>
        </>
      );
    case "code":
      return (
        <>
          <div className="file">App.tsx</div>
          <pre><b>import</b> {"{ Dashboard }"}<br />{"  "}<b>from</b> <i>{'"./features"'}</i>;<br /><br /><b>export default function</b><br />App() {"{"}<br />{"  "}<b>return</b> {"("}<br />{"    "}&lt;Dashboard /&gt;<br />{"  );"}<br />{"}"}</pre>
        </>
      );
    case "visual":
      return (
        <div className="mini-canvas">
          <img
            src="/assets/terrain.webp"
            alt="Emerald hills in sample project"
            loading="lazy"
            decoding="async"
          />
          <div className="controls">
            <div className="mini-block">
              <b>Dashboard</b>
              <span />
              <span />
            </div>
            <div className="mini-block">
              <b>Properties</b>
              <span />
              <span />
            </div>
            <div className="mini-block">
              <b>Grid layout</b>
              <span />
            </div>
          </div>
        </div>
      );
    case "git":
      return (
        <>
          <div className="file">main (4 commits)</div>
          {GIT_COMMITS.map((commit) => (
            <div className="gitrow" key={commit.hash}>
              <i />
              {commit.message}
              <small>{commit.hash}</small>
            </div>
          ))}
        </>
      );
    case "data":
      return (
        <>
          <div className="file">Invoices (4 rows)</div>
          <table className="mini-table">
            <thead>
              <tr>
                <th>ID</th>
                <th>Amount</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {INVOICE_ROWS.map((row) => (
                <tr key={row.id}>
                  <td>{row.id}</td>
                  <td>{row.amount}</td>
                  <td>{row.status}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      );
    case "media":
      return (
        <>
          <img
            className="media-image"
            src="/assets/terrain.webp"
            alt="Illustrative video preview"
            loading="lazy"
            decoding="async"
          />
          <div className="timeline" aria-hidden="true">
            {Array.from({ length: MEDIA_WAVEFORM_BARS }, (_, index) => (
              <i key={index} />
            ))}
          </div>
          <div className="timeline audio" aria-hidden="true">
            {Array.from({ length: MEDIA_AUDIO_BARS }, (_, index) => (
              <i key={index} />
            ))}
          </div>
          <div className="file media-caption">00:12  Review and approve invoices.</div>
        </>
      );
  }
}

export function FeaturePanel({ feature }: { feature: CarouselFeature }) {
  return (
    <div className="panel-inner">
      <div className="mini-top">
        <span className="mini-dot" />
        Masih Awam <span className="tools">⌘  ◇  ×</span>
      </div>
      <div className="mini-body">
        <div className="mini-sidebar">
          {feature.tree.map((item, index) => (
            <div key={item} className={index === 1 ? "sel" : undefined}>
              {index === 0 ? "▾ " : ""}
              {item}
            </div>
          ))}
        </div>
        <div className="mini-content">
          <FeatureContent kind={feature.id} />
        </div>
      </div>
    </div>
  );
}
