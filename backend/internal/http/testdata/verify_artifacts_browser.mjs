import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const BASE_URL = process.env.MAWAM_BASE_URL;
const SESSION_COOKIE = process.env.MAWAM_SESSION_COOKIE;
if (!BASE_URL || !SESSION_COOKIE) {
  throw new Error("MAWAM_BASE_URL and MAWAM_SESSION_COOKIE are required");
}

const TMP_ROOT = `/tmp/mawam-artifacts-chrome-${process.pid}`;
const CDP_PORT = 19220 + (process.pid % 1000);
fs.rmSync(TMP_ROOT, { recursive: true, force: true });
fs.mkdirSync(TMP_ROOT, { recursive: true });

let chrome;
try {
  chrome = spawn("/home/farismnrr/.local/bin/google-chrome", [
    "--headless=new",
    "--no-sandbox",
    "--disable-gpu",
    "--autoplay-policy=no-user-gesture-required",
    "--use-fake-device-for-media-stream",
    "--use-fake-ui-for-media-stream",
    `--remote-debugging-port=${CDP_PORT}`,
    `--user-data-dir=${TMP_ROOT}`,
    "--window-size=1280,900",
    "about:blank",
  ], { stdio: "ignore" });

  let targets;
  for (let i = 0; i < 40; i++) {
    try {
      const r = await fetch(`http://127.0.0.1:${CDP_PORT}/json`);
      targets = await r.json();
      if (Array.isArray(targets) && targets.length > 0) break;
    } catch {}
    await new Promise((r) => setTimeout(r, 200));
  }
  const pageTarget = targets.find((t) => t.type === "page") || targets[0];
  const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);
  await new Promise((res, rej) => {
    ws.addEventListener("open", res, { once: true });
    ws.addEventListener("error", rej, { once: true });
  });

  let nextId = 1;
  const pending = new Map();
  const networkRequests = [];
  const networkResponses = [];
  const consoleErrors = [];
  const pageErrors = [];

  ws.addEventListener("message", (ev) => {
    const msg = JSON.parse(ev.data.toString());
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject } = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) reject(new Error(JSON.stringify(msg.error)));
      else resolve(msg.result);
    } else if (msg.method === "Network.requestWillBeSent") {
      networkRequests.push(msg.params.request.url);
    } else if (msg.method === "Network.responseReceived") {
      networkResponses.push({ url: msg.params.response.url, status: msg.params.response.status });
    } else if (msg.method === "Runtime.exceptionThrown") {
      pageErrors.push(msg.params.exceptionDetails?.text || "Runtime exception");
    } else if (msg.method === "Console.messageAdded" && msg.params.message?.level === "error") {
      consoleErrors.push(msg.params.message.text);
    }
  });

  const cdp = (method, params = {}) => {
    const id = nextId++;
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params }));
    });
  };

  const evalJS = async (expression) => {
    const res = await cdp("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (res.exceptionDetails) {
      throw new Error("JS eval error: " + JSON.stringify(res.exceptionDetails));
    }
    return res.result?.value;
  };

  await cdp("Page.enable");
  await cdp("Network.enable");
  await cdp("Runtime.enable");
  await cdp("Console.enable");

  await cdp("Network.setCookie", {
    name: "mawam_session",
    value: SESSION_COOKIE,
    url: BASE_URL,
    httpOnly: true,
    sameSite: "Lax",
  });

  await cdp("Page.navigate", { url: `${BASE_URL}/projects` });
  await new Promise((r) => setTimeout(r, 1200));

  const seedResult = await evalJS(`(async () => {
    const me = await fetch('/api/v1/me');
    if (!me.ok) return { ok: false, step: 'auth', status: me.status };
    const createRes = await fetch('/api/v1/projects', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: 'motion-verify',
        name: 'Motion Verify',
        kind: 'general',
        stackId: 'media',
        authoringMode: 'highcode',
        colorId: 'blue',
        elements: []
      })
    });
    if (!createRes.ok) return { ok: false, step: 'create', status: createRes.status, text: await createRes.text() };

    const manifest = JSON.stringify({
      schemaVersion: 1,
      workloadKind: 'media',
      language: 'python',
      artifacts: {
        targets: {
          render: {
            title: 'Render Motion + Audio',
            outputs: [
              { path: 'dist/motion.mp4', label: 'Motion Graphics MP4' },
              { path: 'dist/soundtrack.mp3', label: 'Soundtrack MP3' }
            ]
          },
          assets: {
            title: 'Generate Multi-Format',
            outputs: [
              { path: 'out/icon.svg', label: 'Vector SVG' },
              { path: 'out/badge.png', label: 'Raster PNG' },
              { path: 'out/triangle.glb', label: '3D Triangle GLB' },
              { path: 'out/report.pdf', label: 'Summary PDF' },
              { path: 'out/data.bin', label: 'Raw Binary' }
            ]
          }
        }
      }
    }, null, 2);

    const makefile = [
      '.PHONY: render assets',
      'render:',
      '\\tmkdir -p dist',
      '\\tpython3 render_motion.py',
      '\\tffmpeg -y -framerate 24 -i /sandbox-rw/tmp/frame_%03d.ppm -i /sandbox-rw/tmp/audio.wav -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest -movflags +faststart dist/motion.mp4',
      '\\tffmpeg -y -i /sandbox-rw/tmp/audio.wav -c:a libmp3lame -b:a 128k dist/soundtrack.mp3',
      '',
      'assets:',
      '\\tmkdir -p out',
      '\\tnode gen_assets.mjs'
    ].join('\\n');

    const pySrc = [
      'import math, os, struct, wave',
      'W, H, FPS, DUR = 320, 180, 24, 2',
      'os.makedirs("/sandbox-rw/tmp", exist_ok=True)',
      'for f in range(FPS * DUR):',
      '    t = f / FPS',
      '    cx = int(W * (0.2 + 0.6 * (0.5 + 0.5 * math.sin(t * 3.14))))',
      '    cy = int(H * (0.5 + 0.25 * math.cos(t * 4.2)))',
      '    rows = bytearray()',
      '    header = f"P6\\\\n{W} {H}\\\\n255\\\\n".encode("ascii")',
      '    for y in range(H):',
      '        for x in range(W):',
      '            dx, dy = x - cx, y - cy',
      '            if dx*dx + dy*dy < 26*26:',
      '                rows.extend((245, 158, 11))',
      '            else:',
      '                rows.extend((15, 23, (40 + f * 3) % 200))',
      '    with open(f"/sandbox-rw/tmp/frame_{f:03d}.ppm", "wb") as fp:',
      '        fp.write(header); fp.write(rows)',
      'sr = 22050',
      'with wave.open("/sandbox-rw/tmp/audio.wav", "wb") as wf:',
      '    wf.setnchannels(1); wf.setsampwidth(2); wf.setframerate(sr)',
      '    samples = bytearray()',
      '    for i in range(sr * DUR):',
      '        v = int(12000 * math.sin(2 * math.pi * (220 + 110 * (i / (sr * DUR))) * (i / sr)))',
      '        samples.extend(struct.pack("<h", v))',
      '    wf.writeframes(samples)'
    ].join('\\n');

    const nodeGen = [
      'import fs from "node:fs";',
      'import zlib from "node:zlib";',
      'fs.writeFileSync("out/icon.svg", "<svg xmlns=\\\\"http://www.w3.org/2000/svg\\\\" viewBox=\\\\"0 0 64 64\\\\"><circle cx=\\\\"32\\\\" cy=\\\\"32\\\\" r=\\\\"24\\\\" fill=\\\\"#38bdf8\\\\"/></svg>");',
      'function crc32(buf){let c=0xffffffff;for(const b of buf){c^=b;for(let i=0;i<8;i++)c=(c>>>1)^(c&1?0xedb88320:0);}return(c^0xffffffff)>>>0;}',
      'function chunk(t,d){const l=Buffer.alloc(4);l.writeUInt32BE(d.length,0);const tb=Buffer.from(t,"ascii");const crc=Buffer.alloc(4);crc.writeUInt32BE(crc32(Buffer.concat([tb,d])),0);return Buffer.concat([l,tb,d,crc]);}',
      'const ihdr=Buffer.alloc(13);ihdr.writeUInt32BE(1,0);ihdr.writeUInt32BE(1,4);ihdr[8]=8;ihdr[9]=2;',
      'const idat=zlib.deflateSync(Buffer.from([0,255,0,0]));',
      'fs.writeFileSync("out/badge.png",Buffer.concat([Buffer.from([137,80,78,71,13,10,26,10]),chunk("IHDR",ihdr),chunk("IDAT",idat),chunk("IEND",Buffer.alloc(0))]));',
      'const pos=new Float32Array([0,1,0,-1,-1,0,1,-1,0]);const bin=Buffer.from(pos.buffer);',
      'const jo={asset:{version:"2.0"},scenes:[{nodes:[0]}],nodes:[{mesh:0}],meshes:[{primitives:[{attributes:{POSITION:0}}]}],buffers:[{byteLength:bin.length}],bufferViews:[{buffer:0,byteOffset:0,byteLength:bin.length}],accessors:[{bufferView:0,componentType:5126,count:3,type:"VEC3"}]};',
      'let jb=Buffer.from(JSON.stringify(jo),"utf8");while(jb.length%4!==0)jb=Buffer.concat([jb,Buffer.from(" ")]);',
      'let bb=bin;while(bb.length%4!==0)bb=Buffer.concat([bb,Buffer.from([0])]);',
      'const hdr=Buffer.alloc(12);hdr.write("glTF",0,4,"ascii");hdr.writeUInt32LE(2,4);hdr.writeUInt32LE(12+8+jb.length+8+bb.length,8);',
      'const jh=Buffer.alloc(8);jh.writeUInt32LE(jb.length,0);jh.writeUInt32LE(0x4E4F534A,4);',
      'const bh=Buffer.alloc(8);bh.writeUInt32LE(bb.length,0);bh.writeUInt32LE(0x004E4942,4);',
      'fs.writeFileSync("out/triangle.glb",Buffer.concat([hdr,jh,jb,bh,bb]));',
      'const objs = ["1 0 obj<</Type /Catalog /Pages 2 0 R>>endobj\\\\n","2 0 obj<</Type /Pages /Count 1 /Kids [3 0 R]>>endobj\\\\n","3 0 obj<</Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R>>endobj\\\\n","4 0 obj<</Type /Font /Subtype /Type1 /BaseFont /Helvetica>>endobj\\\\n","5 0 obj<</Length 44>>stream\\\\nBT /F1 12 Tf 20 50 Td (Artifact PDF OK) Tj ET\\\\nendstream\\\\nendobj\\\\n"];',
      'let pdf = "%PDF-1.4\\\\n"; const offs = [0];',
      'for (const o of objs) { offs.push(pdf.length); pdf += o; }',
      'const xrefPos = pdf.length;',
      'pdf += "xref\\\\n0 " + (objs.length + 1) + "\\\\n0000000000 65535 f \\\\n";',
      'for (let i = 1; i < offs.length; i++) pdf += String(offs[i]).padStart(10, "0") + " 00000 n \\\\n";',
      'pdf += "trailer<</Size " + (objs.length + 1) + " /Root 1 0 R>>\\\\nstartxref\\\\n" + xrefPos + "\\\\n%%EOF\\\\n";',
      'fs.writeFileSync("out/report.pdf", pdf);',
      'fs.writeFileSync("out/data.bin",Buffer.from([0xde,0xad,0xbe,0xef,0x01,0x02]));'
    ].join('\\n');

    const csRes = await fetch('/api/v1/projects/motion-verify/files/changeset', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        expectedRevision: 1,
        message: 'seed motion + multi-format project',
        ops: [
          { op: 'upsert', path: 'mawam.workspace.json', content: manifest },
          { op: 'upsert', path: 'Makefile', content: makefile },
          { op: 'upsert', path: 'render_motion.py', content: pySrc },
          { op: 'upsert', path: 'gen_assets.mjs', content: nodeGen }
        ]
      })
    });
    if (!csRes.ok) return { ok: false, step: 'changeset', status: csRes.status, text: await csRes.text() };
    return { ok: true };
  })()`);
  if (!seedResult?.ok) throw new Error("Seed failed: " + JSON.stringify(seedResult));

  await cdp("Page.reload");
  await new Promise((r) => setTimeout(r, 1500));
  networkRequests.length = 0;
  networkResponses.length = 0;

  await evalJS(`(() => {
    const btn = [...document.querySelectorAll('button, a')].find(el => el.textContent.includes('Motion Verify'));
    if (!btn) throw new Error('Motion Verify card not found');
    btn.click();
  })()`);
  await new Promise((r) => setTimeout(r, 1800));

  const beforeReqs = [...networkRequests];
  const beforeChunks = beforeReqs.filter((u) => u.includes("/assets/") && u.endsWith(".js")).map((u) => path.basename(u));
  const beforeArtifactCalls = beforeReqs.filter((u) => u.includes("/ide/artifacts") || u.includes("/ide/media"));
  if (beforeArtifactCalls.length > 0) {
    throw new Error("Unexpected eager artifact/media calls on CODE tab: " + JSON.stringify(beforeArtifactCalls));
  }

  let clickedMedia = false;
  for (let i = 0; i < 30; i++) {
    clickedMedia = await evalJS(`(() => {
      const btn = [...document.querySelectorAll('button')].find(b => b.textContent.trim() === 'MEDIA');
      if (!btn) return false;
      btn.click();
      return true;
    })()`);
    if (clickedMedia) break;
    await new Promise((r) => setTimeout(r, 300));
  }
  if (!clickedMedia) throw new Error("MEDIA tab button not found");
  await new Promise((r) => setTimeout(r, 1500));

  const afterReqs = networkRequests.slice(beforeReqs.length);
  const afterChunks = afterReqs.filter((u) => u.includes("/assets/") && u.endsWith(".js")).map((u) => path.basename(u));

  await evalJS(`(() => {
    const btn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Render Motion + Audio'));
    if (!btn) throw new Error('Render Motion + Audio button not found');
    btn.click();
  })()`);

  let renderReady = false;
  for (let i = 0; i < 60; i++) {
    renderReady = await evalJS(`document.body.innerText.includes('Motion Graphics MP4') && document.body.innerText.includes('Soundtrack MP3')`);
    if (renderReady) break;
    await new Promise((r) => setTimeout(r, 500));
  }
  if (!renderReady) throw new Error("Render Motion + Audio did not complete");

  const selectOption = async (label) => {
    await evalJS(`(() => {
      const opt = [...document.querySelectorAll('[role="option"]')].find(el => el.textContent.includes(${JSON.stringify(label)}));
      if (!opt) throw new Error('Missing option: ' + ${JSON.stringify(label)});
      opt.click();
    })()`);
    await new Promise((r) => setTimeout(r, 900));
  };

  // Explicitly select Motion Graphics MP4, play, seek, verify decoded frames & download.
  await selectOption("Motion Graphics MP4");
  const videoCheck = await evalJS(`(async () => {
    const v = document.querySelector('video');
    if (!v) return { ok: false, reason: 'no video element' };
    if (v.readyState < 1) {
      await new Promise((res) => { v.addEventListener('loadedmetadata', res, { once: true }); setTimeout(res, 5000); });
    }
    await v.play();
    await new Promise((r) => setTimeout(r, 350));
    v.currentTime = 1.0;
    await new Promise((r) => setTimeout(r, 450));
    v.pause();
    const dl = await fetch(v.getAttribute('src') + '?download=1');
    return {
      ok: v.readyState >= 2 && v.duration > 1.5 && v.videoWidth === 320 && v.videoHeight === 180 && v.currentTime >= 0.9 && dl.status === 200,
      readyState: v.readyState,
      duration: v.duration,
      videoWidth: v.videoWidth,
      videoHeight: v.videoHeight,
      currentTime: v.currentTime,
      downloadStatus: dl.status,
      contentDisposition: dl.headers.get('content-disposition'),
      error: v.error ? v.error.message : null
    };
  })()`);
  if (!videoCheck.ok) throw new Error("MP4 videoCheck failed: " + JSON.stringify(videoCheck));

  // Explicitly select Soundtrack MP3, play, seek, verify audio duration & download.
  await selectOption("Soundtrack MP3");
  const audioCheck = await evalJS(`(async () => {
    const a = document.querySelector('audio');
    if (!a) return { ok: false, reason: 'no audio element' };
    if (a.readyState < 1) {
      await new Promise((res) => { a.addEventListener('loadedmetadata', res, { once: true }); setTimeout(res, 5000); });
    }
    await a.play();
    await new Promise((r) => setTimeout(r, 350));
    a.currentTime = 1.0;
    await new Promise((r) => setTimeout(r, 450));
    a.pause();
    const dl = await fetch(a.getAttribute('src') + '?download=1');
    return {
      ok: a.readyState >= 2 && a.duration > 1.5 && a.currentTime >= 0.9 && dl.status === 200,
      readyState: a.readyState,
      duration: a.duration,
      currentTime: a.currentTime,
      downloadStatus: dl.status,
      contentDisposition: dl.headers.get('content-disposition'),
      error: a.error ? a.error.message : null
    };
  })()`);
  if (!audioCheck.ok) throw new Error("MP3 audioCheck failed: " + JSON.stringify(audioCheck));

  // Run second engine target (Node.js) for PNG, SVG, GLB, PDF, and binary fallback.
  await evalJS(`(() => {
    const btn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Generate Multi-Format'));
    if (!btn) throw new Error('Generate Multi-Format button not found');
    btn.click();
  })()`);
  let assetsReady = false;
  for (let i = 0; i < 60; i++) {
    assetsReady = await evalJS(`document.body.innerText.includes('3D Triangle GLB') && document.body.innerText.includes('Summary PDF')`);
    if (assetsReady) break;
    await new Promise((r) => setTimeout(r, 400));
  }
  if (!assetsReady) throw new Error("Generate Multi-Format did not complete");

  await selectOption("Raster PNG");
  const pngCheck = await evalJS(`(() => {
    const img = document.querySelector('img');
    return { ok: Boolean(img && img.complete && img.naturalWidth === 1), w: img?.naturalWidth };
  })()`);
  if (!pngCheck.ok) throw new Error("PNG check failed: " + JSON.stringify(pngCheck));

  await selectOption("Vector SVG");
  const svgCheck = await evalJS(`(() => {
    const img = document.querySelector('img');
    return { ok: Boolean(img && img.complete && img.naturalWidth > 0), w: img?.naturalWidth };
  })()`);
  if (!svgCheck.ok) throw new Error("SVG check failed: " + JSON.stringify(svgCheck));

  await selectOption("3D Triangle GLB");
  const glbCheck = await evalJS(`(() => {
    const canvas = document.querySelector('canvas');
    return { ok: Boolean(canvas && document.body.innerText.includes('1 tris')) };
  })()`);
  if (!glbCheck.ok) throw new Error("GLB check failed: " + JSON.stringify(glbCheck));

  await selectOption("Summary PDF");
  const pdfCheck = await evalJS(`(async () => {
    const dlLink = [...document.querySelectorAll('a')].find(a => a.textContent.includes('Download'));
    const href = dlLink?.getAttribute('href') || '';
    const r = href ? await fetch(href) : null;
    const cd = r?.headers.get('content-disposition') || '';
    const txt = r ? await r.text() : '';
    return {
      ok: Boolean(document.body.innerText.includes('never executed automatically') && r?.status === 200 && cd.includes('attachment') && txt.includes('%PDF-1.4')),
      status: r?.status,
      contentDisposition: cd
    };
  })()`);
  if (!pdfCheck.ok) throw new Error("PDF download-only check failed: " + JSON.stringify(pdfCheck));

  await selectOption("Raw Binary");
  const binCheck = await evalJS(`({ ok: document.body.innerText.includes('never executed automatically') })`);
  if (!binCheck.ok) throw new Error("Binary fallback check failed");

  // Phase 2: Seed media.timeline.json + timeline-driven Makefile, then exercise Subtitles & Timeline tab!
  const p2Seed = await evalJS(`(async () => {
    const tRes = await fetch('/api/v1/projects/motion-verify/ide/timeline');
    const tData = await tRes.json();
    const curRev = tData.revision;
    const manifest = JSON.stringify({
      schemaVersion: 1,
      workloadKind: 'media',
      language: 'python',
      timelinePath: 'media.timeline.json',
      artifacts: {
        targets: {
          render: {
            title: 'Render Motion + Audio',
            outputs: [
              { path: 'dist/motion.mp4', label: 'Motion Graphics MP4' },
              { path: 'dist/captions.vtt', label: 'Indonesian WebVTT' }
            ]
          }
        }
      }
    }, null, 2);
    const tl = JSON.stringify({
      schemaVersion: 1,
      title: 'Narasi Browser Test',
      language: 'id',
      fps: 12,
      width: 320,
      height: 180,
      timingAuthority: 'narration_audio',
      scenes: [
        { id: 's1', title: 'Pembuka', startSec: 0, endSec: 2.0 },
        { id: 's2', title: 'Penutup', startSec: 2.0, endSec: 4.0 }
      ],
      cues: [
        { id: 'c1', sceneId: 's1', startSec: 0, endSec: 2.0, text: 'Halo dari Studio' },
        { id: 'c2', sceneId: 's2', startSec: 2.0, endSec: 4.0, text: 'Animasi mengikuti suara' }
      ]
    }, null, 2);
    const mk = [
      '.PHONY: render',
      'render:',
      '\\tmkdir -p dist',
      '\\tpython3 render_timeline.py',
      '\\tffmpeg -y -framerate 12 -i /sandbox-rw/tmp/p2_frame_%03d.ppm -i "$(MAWAM_VOICEOVER_PATH)" -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest -movflags +faststart dist/motion.mp4'
    ].join('\\n');
    const py = [
      'import json, os',
      'tl = json.load(open(os.environ["MAWAM_TIMELINE_PATH"], "r", encoding="utf-8"))',
      'fps, w, h = int(tl.get("fps", 12)), int(tl.get("width", 320)), int(tl.get("height", 180))',
      'total = max(s["endSec"] for s in tl["scenes"])',
      'os.makedirs("/sandbox-rw/tmp", exist_ok=True)',
      'hdr = f"P6\\\\n{w} {h}\\\\n255\\\\n".encode("ascii")',
      'for f in range(int(round(total * fps))):',
      '    t = f / fps',
      '    sc = next((s for s in tl["scenes"] if s["startSec"] <= t < s["endSec"]), tl["scenes"][-1])',
      '    rgb = (245, 158, 11) if sc["id"] == "s1" else (56, 189, 248)',
      '    with open(f"/sandbox-rw/tmp/p2_frame_{f:03d}.ppm", "wb") as fp:',
      '        fp.write(hdr); fp.write(bytes(rgb) * (w * h))',
      'def fmt(sec):',
      '    ms = int(round(sec * 1000))',
      '    return f"{ms//3600000:02d}:{(ms//60000)%60:02d}:{(ms//1000)%60:02d}.{ms%1000:03d}"',
      'with open("dist/captions.vtt", "w", encoding="utf-8") as vf:',
      '    vf.write("WEBVTT\\\\nLanguage: id\\\\n\\\\n")',
      '    for i, c in enumerate(tl["cues"], 1):',
      '        st, en, tx = c["startSec"], c["endSec"], c["text"]',
      '        vf.write(f"{i}\\\\n{fmt(st)} --> {fmt(en)}\\\\n{tx}\\\\n\\\\n")'
    ].join('\\n');
    const cs = await fetch('/api/v1/projects/motion-verify/files/changeset', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        expectedRevision: curRev,
        message: 'add phase 2 timeline',
        ops: [
          { op: 'upsert', path: 'mawam.workspace.json', content: manifest },
          { op: 'upsert', path: 'media.timeline.json', content: tl },
          { op: 'upsert', path: 'Makefile', content: mk },
          { op: 'upsert', path: 'render_timeline.py', content: py }
        ]
      })
    });
    return { ok: cs.ok, status: cs.status };
  })()`);
  if (!p2Seed.ok) throw new Error("Phase 2 seed failed: " + JSON.stringify(p2Seed));

  await evalJS(`(() => {
    const refBtn = [...document.querySelectorAll('button')].find(b => b.getAttribute('aria-label') === 'Refresh artifacts');
    if (refBtn) refBtn.click();
  })()`);
  await new Promise((r) => setTimeout(r, 1000));

  await evalJS(`(() => {
    const btn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Subtitles & Timeline'));
    if (!btn) throw new Error('Subtitles & Timeline tab not found');
    btn.click();
  })()`);
  let tlLoaded = false;
  for (let i = 0; i < 30; i++) {
    tlLoaded = await evalJS(`document.body.innerText.includes('Narasi Browser Test')`);
    if (tlLoaded) break;
    await new Promise((r) => setTimeout(r, 300));
  }
  if (!tlLoaded) throw new Error("TimelineStudioPanel did not load");

  // Test browser MediaRecorder start/stop with fake test device.
  await evalJS(`(() => {
    const recBtn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Record Voice'));
    if (!recBtn) throw new Error('Record Voice button not found');
    recBtn.click();
  })()`);
  await new Promise((r) => setTimeout(r, 1200));
  await evalJS(`(() => {
    const stopBtn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Stop Recording'));
    if (!stopBtn) throw new Error('Stop Recording button not found');
    stopBtn.click();
  })()`);
  await new Promise((r) => setTimeout(r, 700));
  const micAudition = await evalJS(`document.body.innerText.includes('Audition Recording')`);
  if (!micAudition) throw new Error("MediaRecorder did not produce Audition Recording");
  await evalJS(`(() => {
    const discBtn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Discard'));
    if (discBtn) discBtn.click();
  })()`);

  // Upload a real 4.0s WAV voiceover via /ide/media-inputs, then retime, save, and regenerate!
  const wavUpload = await evalJS(`(async () => {
    const sr = 16000, dur = 4.0, n = sr * dur, dataLen = n * 2;
    const buf = new ArrayBuffer(44 + dataLen);
    const dv = new DataView(buf);
    const writeStr = (o, s) => { for (let i = 0; i < s.length; i++) dv.setUint8(o + i, s.charCodeAt(i)); };
    writeStr(0, 'RIFF'); dv.setUint32(4, 36 + dataLen, true); writeStr(8, 'WAVEfmt ');
    dv.setUint32(16, 16, true); dv.setUint16(20, 1, true); dv.setUint16(22, 1, true);
    dv.setUint32(24, sr, true); dv.setUint32(28, sr * 2, true); dv.setUint16(32, 2, true); dv.setUint16(34, 16, true);
    writeStr(36, 'data'); dv.setUint32(40, dataLen, true);
    const fd = new FormData();
    fd.append('file', new Blob([buf], { type: 'audio/wav' }), 'dub-id-4s.wav');
    const up = await fetch('/api/v1/projects/motion-verify/ide/media-inputs', { method: 'POST', body: fd });
    const asset = await up.json();
    if (!up.ok) return { ok: false, status: up.status, asset };
    const tlRes = await fetch('/api/v1/projects/motion-verify/ide/timeline');
    const tlData = await tlRes.json();
    const tl = tlData.timeline;
    tl.voiceover = { inputAssetId: asset.id, sha256: asset.sha256, filename: asset.filename, durationSec: asset.durationSec };
    const retRes = await fetch('/api/v1/projects/motion-verify/ide/timeline/retime', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ timeline: tl, apply: true, expectedRevision: tlData.revision })
    });
    return { ok: retRes.ok, durationSec: asset.durationSec };
  })()`);
  if (!wavUpload.ok) throw new Error("Phase 2 WAV upload+retime failed: " + JSON.stringify(wavUpload));

  // Switch back to Artifacts & regenerate video from the 4.0s voiceover!
  await evalJS(`(() => {
    const btn = [...document.querySelectorAll('button')].find(b => b.textContent.trim() === 'Artifacts');
    if (btn) btn.click();
  })()`);
  await new Promise((r) => setTimeout(r, 700));
  await evalJS(`(() => {
    const btn = [...document.querySelectorAll('button')].find(b => b.textContent.includes('Render Motion + Audio'));
    if (!btn) throw new Error('Render Motion + Audio button not found for Phase 2');
    btn.click();
  })()`);

  let p2Ready = false;
  for (let i = 0; i < 60; i++) {
    p2Ready = await evalJS(`document.body.innerText.includes('Indonesian WebVTT')`);
    if (p2Ready) break;
    await new Promise((r) => setTimeout(r, 500));
  }
  if (!p2Ready) throw new Error("Phase 2 regenerate did not produce Indonesian WebVTT");

  await selectOption("Motion Graphics MP4");
  const p2VideoCheck = await evalJS(`(async () => {
    const v = document.querySelector('video');
    if (!v) return { ok: false };
    if (v.readyState < 1) {
      await new Promise((res) => { v.addEventListener('loadedmetadata', res, { once: true }); setTimeout(res, 5000); });
    }
    const tracks = [...v.querySelectorAll('track')].map(t => t.getAttribute('label'));
    return { ok: v.duration >= 3.8 && tracks.includes('Indonesian WebVTT'), duration: v.duration, tracks };
  })()`);
  if (!p2VideoCheck.ok) throw new Error("Phase 2 regenerated MP4 check failed: " + JSON.stringify(p2VideoCheck));

  const layoutCheck = await evalJS(`({
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
    overflow: document.documentElement.scrollWidth > window.innerWidth
  })`);
  if (layoutCheck.overflow) throw new Error("Horizontal overflow detected: " + JSON.stringify(layoutCheck));

  const range206Count = networkResponses.filter((r) => r.url.includes("/ide/artifacts/") && r.status === 206).length;
  if (range206Count < 1) throw new Error("Expected HTTP 206 Partial Content during media playback/seek");
  if (consoleErrors.length > 0 || pageErrors.length > 0) {
    throw new Error("Browser errors observed: " + JSON.stringify({ consoleErrors, pageErrors }));
  }

  console.log(JSON.stringify({
    beforeRequestCount: beforeReqs.length,
    beforeArtifactCalls,
    beforeChunksCount: beforeChunks.length,
    afterMediaTabNewChunks: afterChunks,
    videoCheck,
    audioCheck,
    pngCheck,
    svgCheck,
    glbCheck,
    pdfCheck,
    binCheck,
    micAudition,
    p2VideoCheck,
    range206Count,
    layoutCheck,
    consoleErrors,
    pageErrors,
  }, null, 2));

  ws.close();
} finally {
  try { chrome?.kill("SIGKILL"); } catch {}
  fs.rmSync(TMP_ROOT, { recursive: true, force: true });
}
