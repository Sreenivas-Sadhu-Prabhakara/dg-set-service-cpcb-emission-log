/* DG Set Service & CPCB Emission Log — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the retrofit logic, the service tiers or the hour arithmetic to drift out
 * of step with the one that is tested.
 *
 * Everything is built with createElement and textContent, never innerHTML: a
 * note, a serial or a consent number is whatever the owner typed and it goes
 * into the page as text, never as markup. Sizes come from classes, never from
 * injected inline styles, so the strict content policy in the page head stays
 * strict. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      var v = params[k];
      if (v === undefined || v === null) return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(v));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }
  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  var state = null;     // last /api/state
  var lastBoard = null; // last /api/board (powers the board and the RECD verdicts)
  var correcting = null; // {seq, assetId} when the log form is correcting an entry

  function currentSite() { var s = byId("site"); return s && s.value !== null ? s.value : "*"; }
  function asOf() { var v = byId("asof").value; return v || undefined; }
  // "*" means all sites, which the server reads as an absent site parameter;
  // any other value (including the empty string, the unnamed site) is sent.
  function scope() {
    var s = currentSite();
    return s === "*" ? { asOf: asOf() } : { site: s, asOf: asOf() };
  }

  function levelColour(level) {
    switch (level) {
      case "overdue": case "urgent": return "red";
      case "warn": case "notice": case "unknown": return "amber";
      case "ok": return "green";
      default: return "grey";
    }
  }
  function chip(colour, text) { return el("span", "chip " + (colour || "grey"), text); }
  function fuelStr(centiL) { return (centiL / 100).toFixed(2); }

  var recdLabel = {
    "unknown": "not known", "not-fitted": "not fitted", "fitted": "RECD fitted",
    "converted": "converted (gas / dual fuel)", "replaced": "set replaced", "exempt": "exempt (documented)"
  };

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + b.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    // Reload the board whenever it (or the RECD view it feeds) is opened, so a
    // genset logged a moment ago is reflected rather than a stale snapshot.
    if (name === "board") loadBoard().catch(fail);
    if (name === "log") loadLog();
    if (name === "recd") loadBoard().then(drawRecd).catch(fail);
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- the board ---------- */

  function drawCounts(s) {
    var host = byId("board-counts");
    clear(host);
    [
      ["Need action", s.needAttention, s.needAttention ? "amber" : "green"],
      ["Service due", s.serviceDue, s.serviceDue ? "amber" : "grey"],
      ["Retrofit open", s.retrofitOpen, s.retrofitOpen ? "red" : "grey"],
      ["Consent due", s.consentDue, s.consentDue ? "amber" : "grey"],
      ["Can't judge", s.unjudged, s.unjudged ? "amber" : "grey"],
      ["Total", s.total, "grey"]
    ].forEach(function (row) {
      var c = el("div", "c " + row[2]);
      c.appendChild(el("div", "n", row[1]));
      c.appendChild(el("div", "l", row[0]));
      host.appendChild(c);
    });
  }

  function dim(host, k, node) {
    var d = el("div", "dim");
    d.appendChild(el("div", "k", k));
    var v = el("div", "v");
    v.appendChild(node);
    d.appendChild(v);
    host.appendChild(d);
  }

  function boardCard(row) {
    var a = row.asset;
    var card = el("div", "gcard " + levelColour(row.worst));
    var head = el("div", "ghead");
    head.appendChild(el("span", "gname", a.id));
    if (a.site) head.appendChild(el("span", "gsite", a.site));
    head.appendChild(chip(levelColour(row.worst), row.worst === "none" || row.worst === "ok" ? "no action" : "attention"));
    card.appendChild(head);

    var meta = a.capacityKW ? (a.capacityKW + " kW") : "capacity not set";
    if (a.make || a.model) meta += " · " + [a.make, a.model].filter(Boolean).join(" ");
    if (a.manufactureDate) meta += " · made " + a.manufactureDate;
    card.appendChild(el("p", "gmeta", meta));

    var dims = el("div", "dims");

    var hours = el("span");
    if (row.usage.hasReadings) {
      hours.appendChild(el("strong", null, row.usage.currentHours + " h"));
      hours.appendChild(el("span", null, " · read " + row.usage.lastReadingOn));
      if (row.usage.meterWentBack) hours.appendChild(el("span", "badge warn", "meter check"));
    } else { hours.appendChild(el("span", null, "no reading logged")); }
    dim(dims, "Running hours", hours);

    var svc = el("span");
    svc.appendChild(chip(row.service.colour, row.service.label));
    dim(dims, "Service", svc);

    var recd = el("span");
    recd.appendChild(chip(row.retrofit.colour, row.retrofit.headline));
    if (row.retrofit.ruleLoaded && row.retrofit.unverified) recd.appendChild(el("span", "badge warn", "unconfirmed"));
    dim(dims, "RECD / retrofit", recd);

    var con = el("span");
    con.appendChild(chip(row.consent.colour, row.consent.label));
    dim(dims, "Consent to Operate", con);

    card.appendChild(dims);

    if (row.flags && row.flags.length) {
      var ul = el("ul", "flags");
      row.flags.forEach(function (f) { ul.appendChild(el("li", null, f)); });
      card.appendChild(ul);
    }

    var acts = el("div", "gacts");
    var log = el("button", null, "Log hours"); log.type = "button";
    log.addEventListener("click", function () { byId("log-asset").value = a.id; show("log"); byId("log-asset").dispatchEvent(new Event("change")); });
    acts.appendChild(log);
    var edit = el("button", null, "Edit"); edit.type = "button";
    edit.addEventListener("click", function () { loadAssetIntoForm(a); });
    acts.appendChild(edit);
    var rm = el("button", "danger", "Remove"); rm.type = "button";
    rm.addEventListener("click", function () { removeAsset(a); });
    acts.appendChild(rm);
    card.appendChild(acts);
    return card;
  }

  function drawBoard(board) {
    lastBoard = board;
    byId("fleet-headline").textContent = board.headline;
    var chainLine = byId("chain-line");
    if (board.summary && !board.summary.chainOK) {
      chainLine.hidden = false;
      chainLine.textContent = "The log's tamper-evident chain is broken at entry #" + board.summary.chainBrokenAt +
        ". The data file has been changed outside this tool; the figures above may not be trustworthy.";
    } else { chainLine.hidden = true; }
    drawCounts(board.summary);
    var host = byId("board-body");
    clear(host);
    byId("board-empty").hidden = board.rows.length > 0;
    board.rows.forEach(function (row) { host.appendChild(boardCard(row)); });
  }

  function loadBoard() {
    return api("GET", "api/board" + query(scope())).then(drawBoard);
  }

  function removeAsset(a) {
    api("DELETE", "api/asset" + query({ id: a.id }))
      .then(function () { flash("Removed " + a.id + ".", "ok"); return refresh(); })
      .catch(fail);
  }

  /* ---------- the genset form ---------- */

  function loadAssetIntoForm(a) {
    byId("a-id").value = a.id || "";
    byId("a-site").value = a.site || "";
    byId("a-make").value = a.make || "";
    byId("a-model").value = a.model || "";
    byId("a-serial").value = a.serial || "";
    byId("a-capacity").value = a.capacityKW ? String(a.capacityKW) : "";
    byId("a-manufactured").value = a.manufactureDate || "";
    byId("a-commissioned").value = a.commissionedOn || "";
    byId("a-state").value = a.stateCode || "";
    byId("a-norm").value = a.emissionNorm || "unknown";
    byId("a-recd").value = a.recdStatus || "unknown";
    byId("a-recd-on").value = a.recdFittedOn || "";
    byId("a-recd-pct").value = a.recdCapturePercent || 0;
    var svc = a.service || {};
    byId("a-svc-hours").value = svc.intervalHours || 0;
    byId("a-svc-months").value = svc.intervalMonths || 0;
    byId("a-svc-notice").value = svc.noticeHours || 0;
    var c = a.consent || {};
    byId("c-number").value = c.number || "";
    byId("c-authority").value = c.authority || "";
    byId("c-granted").value = c.grantedOn || "";
    byId("c-printed").value = c.printedValidUntil || "";
    byId("c-fee").value = c.feePaidUntil || "";
    byId("c-docref").value = c.docRef || "";
    byId("a-docref").value = a.docRef || "";
    byId("a-notes").value = a.notes || "";
    show("gensets");
    window.scrollTo(0, 0);
  }

  byId("asset-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = {
      id: byId("a-id").value, site: byId("a-site").value,
      make: byId("a-make").value, model: byId("a-model").value, serial: byId("a-serial").value,
      capacityKW: byId("a-capacity").value,
      manufactureDate: byId("a-manufactured").value, commissionedOn: byId("a-commissioned").value,
      stateCode: byId("a-state").value, emissionNorm: byId("a-norm").value,
      recdStatus: byId("a-recd").value, recdFittedOn: byId("a-recd-on").value,
      recdCapturePercent: Number(byId("a-recd-pct").value) || 0,
      service: {
        intervalHours: Number(byId("a-svc-hours").value) || 0,
        intervalMonths: Number(byId("a-svc-months").value) || 0,
        noticeHours: Number(byId("a-svc-notice").value) || 0
      },
      consent: {
        number: byId("c-number").value, authority: byId("c-authority").value,
        grantedOn: byId("c-granted").value, printedValidUntil: byId("c-printed").value,
        feePaidUntil: byId("c-fee").value, docRef: byId("c-docref").value
      },
      docRef: byId("a-docref").value, notes: byId("a-notes").value
    };
    api("PUT", "api/asset", body)
      .then(function (saved) { flash("Saved " + saved.id + ".", "ok"); byId("asset-form").reset(); return refresh(); })
      .catch(fail);
  });

  /* ---------- the log ---------- */

  function logAsset() { var s = byId("log-asset"); return s ? s.value : ""; }

  byId("log-asset").addEventListener("change", loadLog);
  byId("log-type").addEventListener("change", function () {
    byId("log-svctype-field").hidden = byId("log-type").value !== "service";
  });

  function setCorrecting(entry) {
    correcting = { seq: entry.seq, assetId: entry.assetId };
    byId("log-type").value = entry.type;
    byId("log-svctype-field").hidden = entry.type !== "service";
    byId("log-date").value = entry.eventDate || "";
    byId("log-hours").value = String(entry.hourMeter);
    byId("log-fuel").value = entry.fuelCentiL ? fuelStr(entry.fuelCentiL) : "";
    byId("log-svctype").value = entry.serviceType || "";
    byId("log-note").value = entry.note || "";
    var banner = byId("log-correcting");
    banner.hidden = false;
    banner.textContent = "Correcting entry #" + entry.seq + ". Saving writes a new line that supersedes it; the old line stays, struck through.";
    byId("log-save").textContent = "Save the correction";
    byId("log-cancel-correct").hidden = false;
    window.scrollTo(0, byId("panel-log").offsetTop);
  }
  function clearCorrecting() {
    correcting = null;
    byId("log-correcting").hidden = true;
    byId("log-save").textContent = "Add to the log";
    byId("log-cancel-correct").hidden = true;
  }
  byId("log-cancel-correct").addEventListener("click", function () { clearCorrecting(); byId("log-form").reset(); setLogDefaults(); });

  function setLogDefaults() {
    if (state) byId("log-date").value = state.today;
    byId("log-type").value = "reading";
    byId("log-svctype-field").hidden = true;
  }

  byId("log-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var id = logAsset();
    if (!id) { flash("Add a genset first, then log against it.", "bad"); return; }
    if (correcting && correcting.assetId !== id) { flash("Finish or cancel the correction on the other genset first.", "bad"); return; }
    var body = {
      assetId: id, type: byId("log-type").value, eventDate: byId("log-date").value,
      hourMeter: byId("log-hours").value, fuelLitres: byId("log-fuel").value,
      serviceType: byId("log-type").value === "service" ? byId("log-svctype").value : "",
      note: byId("log-note").value, docRef: "",
      supersedes: correcting ? correcting.seq : 0
    };
    api("POST", "api/log", body)
      .then(function (saved) {
        flash(correcting ? ("Correction saved as entry #" + saved.seq + ".") : ("Logged as entry #" + saved.seq + "."), "ok");
        clearCorrecting();
        byId("log-form").reset();
        setLogDefaults();
        return refresh(true).then(loadLog);
      })
      .catch(fail);
  });

  function loadLog() {
    var id = logAsset();
    byId("log-export").setAttribute("href", "api/log.csv" + query({ id: id }));
    if (!id) { clear(byId("log-table").querySelector("tbody")); byId("log-empty").hidden = false; byId("log-empty").textContent = "Add a genset first."; return Promise.resolve(); }
    return api("GET", "api/log" + query({ id: id })).then(drawLog).catch(fail);
  }

  function drawLog(resp) {
    var body = byId("log-table").querySelector("tbody");
    clear(body);
    byId("log-empty").hidden = resp.entries.length > 0;
    byId("log-empty").textContent = "No entries for this genset yet.";
    var heads = byId("log-table").querySelectorAll("thead th");
    resp.entries.forEach(function (v) {
      var e = v.entry;
      var tr = el("tr", v.superseded ? "void" : null);
      tr.appendChild(el("td", "mono", "#" + e.seq));
      var on = el("td", "mono");
      on.appendChild(document.createTextNode(e.eventDate));
      if (e.supersedes) on.appendChild(el("span", "tag2", " corrects #" + e.supersedes));
      if (v.superseded) on.appendChild(el("span", "tag2", " corrected by #" + v.supersededBy));
      tr.appendChild(on);
      tr.appendChild(el("td", "num", e.hourMeter));
      tr.appendChild(el("td", "num", e.fuelCentiL ? fuelStr(e.fuelCentiL) : "—"));
      tr.appendChild(el("td", null, e.type === "service" ? ("service" + (e.serviceType ? " · " + e.serviceType : "")) : "reading"));
      tr.appendChild(el("td", null, e.note || ""));
      var act = el("td");
      if (!v.superseded) {
        var b = el("button", null, "Correct"); b.type = "button";
        b.addEventListener("click", function () { setCorrecting(e); });
        act.appendChild(b);
      }
      tr.appendChild(act);
      // Label each cell so the phone stack (thead is hidden there) still names
      // every figure; without this the hours and the Correct button sit off the
      // right edge of a 390px screen behind a horizontal scroll.
      Array.prototype.forEach.call(tr.cells, function (c, i) {
        if (heads[i] && heads[i].textContent) c.setAttribute("data-label", heads[i].textContent);
      });
      body.appendChild(tr);
    });
  }

  /* ---------- emission & RECD ---------- */

  function drawRecd() {
    var host = byId("recd-verdicts");
    clear(host);
    if (!lastBoard || !lastBoard.rows.length) {
      host.appendChild(el("p", "empty", "No gensets to judge yet."));
    } else {
      lastBoard.rows.forEach(function (row) { host.appendChild(verdictPanel(row)); });
    }
    drawRules();
  }

  function verdictPanel(row) {
    var v = row.retrofit, a = row.asset;
    var box = el("div", "verdict " + v.colour);
    var head = el("div", "vhead");
    head.appendChild(el("span", "vname", a.id + (a.site ? " · " + a.site : "")));
    if (v.ruleLoaded && v.unverified) head.appendChild(el("span", "unver", "rule unconfirmed"));
    box.appendChild(head);
    box.appendChild(el("div", "vverdict", v.headline));
    box.appendChild(el("p", "vreason", v.reason));

    var facts = [];
    facts.push((a.capacityKW ? a.capacityKW + " kW" : "capacity not set"));
    facts.push(a.manufactureDate ? ("made " + a.manufactureDate + ", " + v.ageYears + " yr") : "made date not set");
    facts.push(row.usage.hasReadings ? (row.usage.currentHours + " running hours") : "no hour reading");
    facts.push("RECD: " + (recdLabel[a.recdStatus] || a.recdStatus));
    if (v.deadline) facts.push("comply by " + v.deadline);
    box.appendChild(el("p", "vfacts", facts.join(" · ")));

    if (v.ruleLoaded) {
      var cite = el("p", "vcite");
      cite.appendChild(document.createTextNode("Rule: " + v.ruleState + (v.ruleOrderDate ? ", order " + v.ruleOrderDate : "") + ". "));
      if (v.ruleNote) cite.appendChild(document.createTextNode(v.ruleNote + " "));
      if (v.ruleSource) {
        var link = el("a", null, v.ruleSource);
        link.href = v.ruleSource; link.target = "_blank"; link.rel = "noopener noreferrer";
        cite.appendChild(link);
      }
      box.appendChild(cite);
    }
    return box;
  }

  function drawRules() {
    var seedHost = byId("seed-buttons");
    clear(seedHost);
    (state.seedRules || []).forEach(function (seed) {
      var b = el("button", "btn ghost", (seed.loaded ? "Reload " : "Add the shipped ") + seed.state + " rule");
      b.type = "button";
      b.addEventListener("click", function () {
        api("POST", "api/rule/seed" + query({ code: seed.code }))
          .then(function () { flash("Loaded the " + seed.state + " rule. It is unconfirmed — check it against your board, then confirm it.", "ok"); return refresh(); })
          .catch(fail);
      });
      seedHost.appendChild(b);
    });

    var host = byId("rules-list");
    clear(host);
    if (!state.stateRules || !state.stateRules.length) {
      host.appendChild(el("p", "empty", "No retrofit rules loaded. Add a shipped one above, or enter your own."));
      return;
    }
    state.stateRules.forEach(function (r) {
      var card = el("div", "rule");
      var head = el("div", "rhead");
      head.appendChild(el("span", "rname", r.state));
      head.appendChild(r.confirmed ? el("span", "badge", "confirmed") : el("span", "badge warn", "unconfirmed"));
      card.appendChild(head);
      var band = r.minKW + "–" + (r.maxKW || "∞") + " kW";
      var gate = r.madeBeforeDate ? ("made before " + r.madeBeforeDate) : (r.ageYearsTrigger ? ("older than " + r.ageYearsTrigger + " yr") : "all in-use sets");
      var life = (r.usefulLifeYears || "—") + " yr / " + (r.usefulLifeHours || "—") + " h useful life";
      var deadline = (r.orderDate && r.complyWithinDays) ? ("comply " + r.complyWithinDays + " days from " + r.orderDate) : "deadline not set";
      card.appendChild(el("p", "rbody", band + " · " + gate + " · " + life + " · min capture " + r.minCapturePercent + "% · " + deadline));
      if (r.note) card.appendChild(el("p", "rbody", r.note));
      if (r.source) {
        var cite = el("p", "rcite");
        var link = el("a", null, r.source); link.href = r.source; link.target = "_blank"; link.rel = "noopener noreferrer";
        cite.appendChild(document.createTextNode("Source: ")); cite.appendChild(link);
        card.appendChild(cite);
      }
      var acts = el("div", "racts");
      var edit = el("button", null, "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { loadRuleIntoForm(r); });
      acts.appendChild(edit);
      if (!r.confirmed) {
        var conf = el("button", null, "Confirm it"); conf.type = "button";
        conf.addEventListener("click", function () { var copy = Object.assign({}, r); copy.confirmed = true; saveRule(copy); });
        acts.appendChild(conf);
      }
      var rm = el("button", "danger", "Remove"); rm.type = "button";
      rm.addEventListener("click", function () {
        api("DELETE", "api/rule" + query({ code: r.code })).then(function () { flash("Removed the " + r.state + " rule.", "ok"); return refresh(); }).catch(fail);
      });
      acts.appendChild(rm);
      card.appendChild(acts);
      host.appendChild(card);
    });
  }

  function loadRuleIntoForm(r) {
    byId("r-state").value = r.code || "";
    byId("r-source").value = r.source || "";
    byId("r-minkw").value = r.minKW || 0;
    byId("r-maxkw").value = r.maxKW || 0;
    byId("r-age").value = r.ageYearsTrigger || 0;
    byId("r-madebefore").value = r.madeBeforeDate || "";
    byId("r-uly").value = r.usefulLifeYears || 0;
    byId("r-ulh").value = r.usefulLifeHours || 0;
    byId("r-capture").value = r.minCapturePercent || 0;
    byId("r-order").value = r.orderDate || "";
    byId("r-days").value = r.complyWithinDays || 0;
    byId("r-note").value = r.note || "";
    byId("r-confirmed").checked = !!r.confirmed;
    window.scrollTo(0, byId("rule-form").offsetTop);
  }

  function saveRule(body) {
    return api("PUT", "api/rule", body)
      .then(function (saved) { flash("Saved the " + saved.state + " rule.", "ok"); return refresh(); })
      .catch(fail);
  }

  byId("rule-form").addEventListener("submit", function (e) {
    e.preventDefault();
    if (!byId("r-state").value) { flash("Pick a state for the rule.", "bad"); return; }
    saveRule({
      code: byId("r-state").value, state: "",
      minKW: Number(byId("r-minkw").value) || 0, maxKW: Number(byId("r-maxkw").value) || 0,
      ageYearsTrigger: Number(byId("r-age").value) || 0, madeBeforeDate: byId("r-madebefore").value,
      usefulLifeYears: Number(byId("r-uly").value) || 0, usefulLifeHours: Number(byId("r-ulh").value) || 0,
      minCapturePercent: Number(byId("r-capture").value) || 0,
      complyWithinDays: Number(byId("r-days").value) || 0, orderDate: byId("r-order").value,
      source: byId("r-source").value, note: byId("r-note").value,
      confirmed: byId("r-confirmed").checked
    }).then(function () { byId("rule-form").reset(); });
  });

  /* ---------- settings ---------- */

  function drawSettings() {
    byId("f-name").value = state.fleet.name || "";
    byId("f-locality").value = state.fleet.locality || "";
    byId("f-note").value = state.fleet.note || "";
    byId("t-notice").value = state.tiers.noticeDays;
    byId("t-warn").value = state.tiers.warnDays;
    byId("t-urgent").value = state.tiers.urgentDays;
    byId("sd-hours").value = state.serviceDefaults.intervalHours;
    byId("sd-months").value = state.serviceDefaults.intervalMonths;
    byId("sd-notice").value = state.serviceDefaults.noticeHours;
    byId("data-file").textContent = state.dataFile;
    byId("data-file").setAttribute("title", state.dataFile);
    byId("data-file-full").textContent = state.dataFile;
  }

  function saveSettings(payload) {
    return api("PUT", "api/settings", payload)
      .then(function (fresh) { state = fresh; drawSettings(); flash("Settings saved.", "ok"); return refresh(); })
      .catch(fail);
  }
  byId("settings-save").addEventListener("click", function () {
    saveSettings({
      fleet: { name: byId("f-name").value, locality: byId("f-locality").value, note: byId("f-note").value },
      tiers: { noticeDays: Number(byId("t-notice").value) || 0, warnDays: Number(byId("t-warn").value) || 0, urgentDays: Number(byId("t-urgent").value) || 0 },
      serviceDefaults: { intervalHours: Number(byId("sd-hours").value) || 0, intervalMonths: Number(byId("sd-months").value) || 0, noticeHours: Number(byId("sd-notice").value) || 0 }
    });
  });
  byId("settings-reset").addEventListener("click", function () {
    var t = state.defaults.tierDays;
    saveSettings({
      tiers: { noticeDays: t[0], warnDays: t[1], urgentDays: t[2] },
      serviceDefaults: { intervalHours: state.defaults.intervalHours, intervalMonths: state.defaults.intervalMonths, noticeHours: state.defaults.noticeHours }
    });
  });

  /* ---------- wiring ---------- */

  function fillSelect(select, options, keep) {
    var prev = keep ? select.value : null;
    clear(select);
    options.forEach(function (o) {
      var node = document.createElement("option");
      node.value = o[0]; // always an explicit value
      node.textContent = o[1];
      select.appendChild(node);
    });
    if (prev !== null) {
      for (var i = 0; i < select.options.length; i++) {
        if (select.options[i].value === prev) { select.value = prev; return; }
      }
    }
  }

  function drawSelects() {
    var states = state.states.map(function (s) { return [s[0], s[0] + " · " + s[1]]; });
    fillSelect(byId("a-state"), [["", "— not set —"]].concat(states), true);
    fillSelect(byId("r-state"), [["", "— pick a state —"]].concat(states), true);

    fillSelect(byId("a-norm"), state.emissionNorms.map(function (n) { return [n, n]; }), true);
    fillSelect(byId("a-recd"), state.recdStatuses.map(function (s) { return [s, recdLabel[s] || s]; }), true);

    var siteOpts = [["*", "— all sites —"]].concat(
      state.sites.map(function (s) { return [s, s || "(unnamed site)"]; }));
    fillSelect(byId("site"), siteOpts, true);
    var logOpts = state.assets.map(function (a) { return [a.id, a.id + (a.site ? " · " + a.site : "")]; });
    if (!logOpts.length) logOpts = [["", "— add a genset first —"]];
    fillSelect(byId("log-asset"), logOpts, true);
  }

  // refresh reloads state and the views. Pass true to reload state only.
  function refresh(stateOnly) {
    return api("GET", "api/state").then(function (fresh) {
      state = fresh;
      drawSelects();
      drawSettings();
      if (!byId("panel-recd").hidden) drawRules();
      if (stateOnly) return null;
      return loadBoard().then(function () {
        if (!byId("panel-recd").hidden) drawRecd();
        if (!byId("panel-log").hidden) loadLog();
        return null;
      });
    });
  }

  byId("site").addEventListener("change", function () {
    loadBoard().then(function () { if (!byId("panel-recd").hidden) drawRecd(); }).catch(fail);
  });
  byId("asof").addEventListener("change", function () {
    loadBoard().then(function () { if (!byId("panel-recd").hidden) drawRecd(); }).catch(fail);
  });

  api("GET", "api/state")
    .then(function (fresh) {
      state = fresh;
      byId("asof").value = fresh.today;
      drawSelects();
      drawSettings();
      setLogDefaults();
      return loadBoard();
    })
    .catch(function (err) { flash("The tool could not be reached: " + (err.message || err), "bad"); });
})();
