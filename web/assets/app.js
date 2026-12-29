/* ACR Claim Builder — the interface. Every figure and every verdict comes from
   the server; this file only draws them and sends what was typed, as typed. */
(function () {
  "use strict";

  var $ = function (id) { return document.getElementById(id); };
  var S = { state: null, claim: null, view: null };

  // h builds an element without innerHTML, so nothing typed can become markup.
  function h(tag, attrs) {
    var el = document.createElement(tag);
    if (attrs) Object.keys(attrs).forEach(function (k) {
      var v = attrs[k];
      if (v === null || v === undefined || v === false) return;
      if (k === "class") el.className = v;
      else if (k === "text") el.textContent = v;
      else if (k.slice(0, 2) === "on") el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? "" : v);
    });
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c === null || c === undefined || c === false) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x) el.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else el.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return el;
  }
  function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) {
        if (!res.ok) throw new Error(data.error || ("the server answered " + res.status));
        return data;
      });
    });
  }

  function flash(msg, level) {
    var f = $("flash");
    f.textContent = msg; f.dataset.level = level || ""; f.hidden = false;
    if (level !== "bad") setTimeout(function () { if (f.textContent === msg) f.hidden = true; }, 6000);
  }
  function fail(err) { flash(err.message || String(err), "bad"); }

  // Money arrives from the server in centavos and is written the way ParsePesos reads it back.
  function pesos(c) {
    var neg = c < 0; if (neg) c = -c;
    var whole = Math.floor(c / 100), cents = c % 100;
    var s = String(whole).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return (neg ? "-" : "") + "PHP " + s + "." + (cents < 10 ? "0" : "") + cents;
  }
  function pesoText(c) { return pesos(c).slice(4); }

  // ---------- tabs ----------
  var tabs = document.querySelectorAll("[data-tab]");
  function show(name) {
    tabs.forEach(function (b) { b.setAttribute("aria-pressed", b.dataset.tab === name ? "true" : "false"); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    // Today is re-read every time a section opens, so a page left open overnight is not a day behind.
    load().then(function () {
      if (name === "trail") drawTrail();
    });
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.dataset.tab); }); });

  function load() {
    return api("GET", "api/state").then(function (st) { S.state = st; drawAll(); }).catch(fail);
  }

  function drawAll() {
    fillSelects();
    drawClaims();
    drawRates();
    drawRules();
  }

  function options(sel, pairs, keep) {
    var was = keep ? sel.value : null;
    clear(sel);
    pairs.forEach(function (p) { sel.appendChild(h("option", { value: p[0], text: p[1] })); });
    if (was !== null) sel.value = was;
  }
  var levelNames = { L1: "Level 1 hospital", L2: "Level 2 hospital", L3: "Level 3 hospital", infirmary: "Infirmary", "birthing-home": "Birthing home", other: "Other" };
  var docNames = { CF1: "CF1", CF2: "CF2", CF4: "CF4", CF5: "CF5", CSF: "Claim Signature Form", ESOA_XML: "eSOA in XML", PBEF: "PBEF", SOOF: "SOOF (with TAPAT)" };

  function fillSelects() {
    var st = S.state;
    var lv = [["", "— choose —"]].concat(st.levels.map(function (l) { return [l, levelNames[l] || l]; }));
    options($("f-level"), lv, true);
    options($("fa-level"), lv, false);
    $("fa-level").value = st.facility.level || "";
    var cats = Object.keys(st.categories).sort().map(function (k) { return [k, k === "" ? "— not recorded —" : st.categories[k]]; });
    options($("f-cat"), cats, true);
    var cls = Object.keys(st.classes).sort().map(function (k) { return [k, k === "" ? "Not set (TAPAT cannot be worked out)" : st.classes[k]]; });
    options($("r-class"), cls, true);
    if (!$("docs").firstChild) {
      st.docs.forEach(function (d) {
        $("docs").appendChild(h("label", { "for": "doc-" + d }, h("input", { type: "checkbox", id: "doc-" + d, "data-doc": d }), " " + (docNames[d] || d)));
      });
      st.levels.forEach(function (l) {
        $("r-levels").appendChild(h("label", { "for": "rl-" + l }, h("input", { type: "checkbox", id: "rl-" + l, "data-level": l, checked: /^L[123]$/.test(l) }), " " + (levelNames[l] || l)));
      });
    }
    $("data-file").textContent = st.dataFile;
  }

  // ---------- claims list ----------
  function urgency(c) {
    var s = c.status;
    if (c.error) return 0;
    if (s.state === "returned") return s.refileLapsed ? 0 : 1;
    if (s.state === "draft") return (c.filingDaysLeft !== undefined && c.filingDaysLeft < 0) ? 2 : 3;
    if (s.state === "filed" || s.state === "refiled") return 4;
    return 5;
  }
  function stateChip(c) {
    var s = c.status;
    if (c.error) return h("span", { class: "chip red", text: "trail inconsistent" });
    var cls = { draft: "", filed: "amber", refiled: "amber", returned: "red", paid: "green", denied: "red" }[s.state] || "";
    var label = s.state === "returned" ? (s.refileLapsed ? "returned, re-filing lapsed" : "returned") : s.state;
    if (s.state === "paid" && s.shortfall > 0) { cls = "amber"; label = "paid short"; }
    return h("span", { class: "chip " + cls, text: label });
  }

  function drawClaims() {
    var list = S.state.claims.slice().sort(function (a, b) { return urgency(a) - urgency(b) || (a.id < b.id ? -1 : 1); });
    var n = { draft: 0, open: 0, returned: 0, paid: 0, denied: 0 };
    list.forEach(function (c) {
      var s = c.status.state;
      if (s === "filed" || s === "refiled") n.open++; else if (n[s] !== undefined) n[s]++;
    });
    clear($("counts")).append(
      h("div", { class: "c" }, h("div", { class: "n", text: String(n.draft) }), h("div", { class: "l", text: "Drafts" })),
      h("div", { class: "c amber" }, h("div", { class: "n", text: String(n.open) }), h("div", { class: "l", text: "With PhilHealth" })),
      h("div", { class: "c red" }, h("div", { class: "n", text: String(n.returned) }), h("div", { class: "l", text: "Returned (RTH)" })),
      h("div", { class: "c green" }, h("div", { class: "n", text: String(n.paid) }), h("div", { class: "l", text: "Paid" })),
      h("div", { class: "c" }, h("div", { class: "n", text: String(n.denied) }), h("div", { class: "l", text: "Denied" })));
    var alerts = clear($("alerts"));
    list.forEach(function (c) {
      if (c.status.state === "returned") alerts.appendChild(h("p", { class: "note", text: c.id + ": " + c.status.message }));
      else if (c.status.state === "draft" && c.filingDaysLeft !== undefined && c.filingDaysLeft < 0)
        alerts.appendChild(h("p", { class: "note", text: c.id + ": the " + S.state.params.filingDays + "-day filing period from discharge ended on " + c.filingDue + ". PhilHealth's late-filing rules apply." }));
    });
    var box = clear($("claim-list"));
    $("claims-empty").hidden = list.length > 0;
    list.forEach(function (c) {
      var u = urgency(c);
      var amount = c.totalKnown ? pesos(c.total) : "no amount";
      var meta = [c.caseRate ? "case rate " + c.caseRate : "no case rate chosen", c.admitted ? "admitted " + c.admitted : "no admission date"];
      if (c.status.state === "draft") {
        if (c.draft) meta.push("DRAFT: a rate figure is unconfirmed");
        if (c.blocking) meta.push(c.blocking + " blocking finding" + (c.blocking > 1 ? "s" : ""));
        if (c.filingDue) meta.push("file by " + c.filingDue);
      } else if (c.status.message) meta.push(c.status.message);
      if (c.error) meta.push(c.error);
      box.appendChild(h("div", { class: "item " + (u <= 1 ? "bad" : u <= 2 ? "warn" : c.status.state === "paid" && !c.status.shortfall ? "ok" : "") },
        h("div", { class: "top" }, h("span", { class: "t", text: c.id + " · " + (c.patient.replace(/^,\s*|,\s*$/g, "") || "no name yet") }), stateChip(c), h("span", { class: "amt", text: amount })),
        h("div", { class: "m", text: meta.join(" · ") }),
        h("div", { class: "acts" },
          h("button", { class: "btn ghost", type: "button", text: "Open in the builder", onclick: function () { openClaim(c.id, "builder"); } }),
          h("button", { class: "btn ghost", type: "button", text: "Filed to paid", onclick: function () { S.claim = c.id; show("trail"); } }))));
    });
  }

  $("new-claim").addEventListener("click", function () { S.claim = null; S.view = null; fillForm(null); drawResult(null); show("builder"); });

  function openClaim(id, tab) {
    return api("GET", "api/claim?id=" + encodeURIComponent(id)).then(function (v) {
      S.claim = id; S.view = v; fillForm(v); drawResult(v);
      if (tab) show(tab);
    }).catch(fail);
  }


  // ---------- builder: the form ----------
  var textFields = { "f-last": "patientLast", "f-first": "patientFirst", "f-middle": "patientMiddle", "f-mname": "memberName",
    "f-accr": "accreditation", "f-pan": "physicianPan", "f-pbefref": "pbefRef", "f-notes": "notes" };
  var dateFields = { "f-birth": "patientBirth", "f-adm": "admitted", "f-dis": "discharged", "f-pbefon": "pbefOn" };
  var selFields = { "f-sex": "patientSex", "f-rel": "relationship", "f-level": "level", "f-type": "patientType",
    "f-disp": "disposition", "f-pbefres": "pbefResult", "f-cat": "category" };

  function fillForm(v) {
    var d = v ? v.claim.data : { relationship: "member", patientType: "inpatient", level: S.state ? S.state.facility.level : "", accreditation: S.state ? S.state.facility.accreditation : "", docs: {} };
    Object.keys(textFields).forEach(function (id) { $(id).value = d[textFields[id]] || ""; });
    Object.keys(dateFields).forEach(function (id) { $(id).value = d[dateFields[id]] || ""; });
    Object.keys(selFields).forEach(function (id) { $(id).value = d[selFields[id]] || ""; });
    if (!d.relationship) $("f-rel").value = "member";
    if (!d.patientType) $("f-type").value = "inpatient";
    $("f-pin").value = v ? v.pinFormatted : "";
    $("f-mpin").value = v ? v.memberPinFormatted : "";
    $("f-soa").value = v ? v.soaTotal : "";
    $("f-dx").value = (d.diagnoses || []).join(", ");
    $("f-px").value = (d.procedures || []).join(", ");
    $("f-c1t").value = d.first ? d.first.type : "PACKAGE"; $("f-c1").value = d.first ? d.first.code : "";
    $("f-c2t").value = d.second ? d.second.type : "ICD10"; $("f-c2").value = d.second ? d.second.code : "";
    $("f-spr").value = d.sprPaid === null || d.sprPaid === undefined ? "" : d.sprPaid;
    $("f-retro").value = d.sprRetroLate === null || d.sprRetroLate === undefined ? "" : d.sprRetroLate;
    S.sprFor = d.sprFor || "";
    S.admittedAt = d.admitted || "";
    document.querySelectorAll("[data-doc]").forEach(function (b) { b.checked = !!(d.docs && d.docs[b.dataset.doc]); });
    $("builder-title").textContent = v ? "Claim " + v.claim.id : "New claim";
    var editable = !v || v.status.editable;
    document.querySelectorAll("#claim-form input, #claim-form select").forEach(function (el) { el.disabled = !editable; });
    $("save").disabled = !editable;
    $("locked").hidden = editable;
    if (!editable) $("locked").textContent = "This claim is " + v.status.state + " and locked. What was filed is kept, frozen, in its trail. To correct it, record the return-to-hospital notice on the Filed to paid tab.";
    $("export").hidden = !v;
    if (v) { $("export").href = "api/export?id=" + encodeURIComponent(v.claim.id); $("export").setAttribute("download", ""); }
    $("discard").hidden = !(v && v.claim.events.length === 0);
    depFields();
  }

  function depFields() {
    var dep = $("f-rel").value !== "member";
    document.querySelectorAll(".field.dep").forEach(function (f) { f.hidden = !dep; });
  }
  $("f-rel").addEventListener("change", depFields);

  // A new admission date means a different 18-month window: the counts typed for the old one are cleared.
  $("f-adm").addEventListener("change", function () {
    if ($("f-adm").value !== S.admittedAt && ($("f-spr").value !== "" || $("f-retro").value !== "")) {
      $("f-spr").value = ""; $("f-retro").value = ""; S.sprFor = "";
      flash("The contribution counts were cleared: they were read for an admission on " + (S.admittedAt || "another day") + ". Re-enter them for the new admission date.", "bad");
    }
    S.admittedAt = $("f-adm").value;
  });
  ["f-spr", "f-retro"].forEach(function (id) { $(id).addEventListener("input", function () { S.sprFor = ""; }); });

  function codes(raw) { return raw.split(/[,;\n]+/).map(function (s) { return s.trim(); }).filter(Boolean); }
  function intOrNull(raw) {
    if (raw.trim() === "") return null;
    var n = Number(raw);
    if (!Number.isInteger(n)) throw new Error("\"" + raw + "\" is not a whole number of months");
    return n;
  }

  function readForm() {
    var d = {};
    Object.keys(textFields).forEach(function (id) { d[textFields[id]] = $(id).value; });
    Object.keys(dateFields).forEach(function (id) { d[dateFields[id]] = $(id).value; });
    Object.keys(selFields).forEach(function (id) { d[selFields[id]] = $(id).value; });
    d.patientPin = $("f-pin").value; d.memberPin = $("f-mpin").value;
    d.diagnoses = codes($("f-dx").value); d.procedures = codes($("f-px").value);
    d.first = $("f-c1").value.trim() ? { type: $("f-c1t").value, code: $("f-c1").value } : null;
    d.second = $("f-c2").value.trim() ? { type: $("f-c2t").value, code: $("f-c2").value } : null;
    d.sprPaid = intOrNull($("f-spr").value); d.sprRetroLate = intOrNull($("f-retro").value);
    d.sprFor = S.sprFor || "";
    d.docs = {};
    document.querySelectorAll("[data-doc]").forEach(function (b) { if (b.checked) d.docs[b.dataset.doc] = true; });
    return { data: d, soaTotal: $("f-soa").value };
  }

  $("claim-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body;
    try { body = readForm(); } catch (e) { fail(e); return; }
    var req = S.claim ? api("PUT", "api/claim?id=" + encodeURIComponent(S.claim), body) : api("POST", "api/claim", body);
    req.then(function (v) {
      S.claim = v.claim.id; S.view = v; fillForm(v); drawResult(v);
      flash("Saved " + v.claim.id + ". The check below is as of today.", "ok");
      load();
      $("result").scrollIntoView({ block: "start" });
    }).catch(fail);
  });

  $("print").addEventListener("click", function () { window.print(); });
  $("discard").addEventListener("click", function () {
    if (!S.claim || !window.confirm("Discard draft " + S.claim + "? It was never filed, so nothing else refers to it.")) return;
    api("DELETE", "api/claim?id=" + encodeURIComponent(S.claim), {}).then(function () {
      flash("Draft " + S.claim + " discarded.", "ok"); S.claim = null; S.view = null; fillForm(null); drawResult(null); show("claims");
    }).catch(fail);
  });

  // ---------- builder: the result ----------
  function sourceLine(source, url) {
    if (!source) return h("span", { class: "basis convention", text: "unverified: this tool's own working assumption" });
    return h("span", null, h("span", { class: "basis statute", text: "sourced" }), " " + source + (url ? " — " + url : ""));
  }

  function drawResult(v) {
    var box = clear($("result"));
    var cands = clear($("candidates"));
    if (!v) { box.appendChild(h("p", { class: "empty", text: "Save the claim to check it. Nothing is checked until it is saved, so the check always matches what is stored." })); return; }
    var a = v.assessment;
    if (a.candidates.length) {
      cands.appendChild(h("p", { class: "hint", text: "Rows in your rate table that price this confinement (" + (levelNames[v.claim.data.level] || v.claim.data.level) + ", admitted " + v.claim.data.admitted + "), highest first. Which one is the first case rate is your coding decision; this list does not make it." }));
      var editable = v.status.editable;
      a.candidates.forEach(function (c) {
        cands.appendChild(h("div", { class: "item" },
          h("div", { class: "top" }, h("span", { class: "t", text: c.codeType + " " + c.code + " — " + c.description }), h("span", { class: "amt", text: pesos(c.amount) })),
          h("div", { class: "m", text: (c.confirmed ? "confirmed" : "NOT confirmed") + " · row " + c.rowId + " · " + (S.state.classes[c.class] || c.class) }),
          editable ? h("div", { class: "acts" },
            h("button", { class: "btn ghost", type: "button", text: "Use as first", onclick: function () { $("f-c1t").value = c.codeType; $("f-c1").value = c.code; } }),
            h("button", { class: "btn ghost", type: "button", text: "Use as second", onclick: function () { $("f-c2t").value = c.codeType; $("f-c2").value = c.code; } })) : null));
      });
    }

    // A locked claim shows the check frozen at its last filing (the server sends that one), not a re-check as of today.
    var locked = !v.status.editable;
    var cls = locked ? "warn" : a.canFile ? "ok" : a.blocking ? "bad" : "warn";
    var verdict = h("div", { class: "verdict " + cls });
    if (a.draft) verdict.appendChild(h("div", { class: "stamp", text: "DRAFT" }));
    verdict.appendChild(h("div", { class: "k", text: (locked ? "Case-rate amount computed when it was filed on " + a.filingOn : "Case-rate amount this tool computes") + (a.draft ? " (unconfirmed figures)" : "") }));
    verdict.appendChild(a.totalKnown ? h("div", { class: "v", text: pesos(a.total) }) : h("div", { class: "v none", text: a.total ? "Incomplete: " + pesos(a.total) + " so far" : "No amount" }));
    if (a.totalNote) verdict.appendChild(h("div", { class: "sub", text: a.totalNote + "." }));
    verdict.appendChild(h("div", { class: "sub", text: locked
      ? "This is the check as it stood at that filing, kept frozen. The claim is now " + v.status.state + ": " + v.status.message.replace(/\.$/, "") + "."
      : a.canFile
      ? "No blocking finding. It can be recorded as filed. That means complete against this tool's checks, not accepted by PhilHealth."
      : (a.blocking + " blocking finding" + (a.blocking === 1 ? "" : "s") + (a.draft ? " and unconfirmed rate figures" : "") + ": fix these before you transmit.") }));
    if (a.filingDue && !locked) verdict.appendChild(h("div", { class: "sub", text: "File by " + a.filingDue + " (" + a.params.filingDays + " days from discharge, as this tool counts them): " + (a.filingDaysLeft >= 0 ? a.filingDaysLeft + " days left." : (-a.filingDaysLeft) + " days late.") }));
    box.appendChild(verdict);

    var lines = h("div", { class: "lines" });
    a.lines.forEach(function (l) {
      lines.appendChild(h("div", { class: "line" },
        h("span", { class: "lbl", text: l.label + (l.code ? " · " + l.codeType + " " + l.code : "") + (l.unconfirmed ? " · unconfirmed" : "") }),
        h("span", { class: "amt" + (l.hasAmount ? "" : " none"), text: l.hasAmount ? pesos(l.amount) : "no amount" }),
        h("span", { class: "why", text: (l.description ? l.description + ". " : "") + l.basis + (l.source ? ". Source: " + l.source + (l.rowId ? " (row " + l.rowId + ")" : "") : "") })));
    });
    if (a.tapat.state !== "applies") {
      lines.appendChild(h("div", { class: "line" },
        h("span", { class: "lbl", text: "TAPAT top-up" }),
        h("span", { class: "amt" + (a.tapat.state === "undetermined" ? " none" : ""), text: a.tapat.state === "undetermined" ? "not worked out" : "does not apply" }),
        h("span", { class: "why", text: a.tapat.why + " — " + a.tapat.source }) ));
    }
    box.append(h("h3", { class: "sub", text: "How the amount is made up" }), lines);

    var blocks = a.findings.filter(function (f) { return f.severity === "block"; });
    var warns = a.findings.filter(function (f) { return f.severity !== "block"; });
    [["Blocking: likely return-to-hospital reasons", blocks], ["Warnings", warns]].forEach(function (g) {
      if (!g[1].length) return;
      var ul = h("ul", { class: "findings" });
      g[1].forEach(function (f) {
        ul.appendChild(h("li", { class: f.severity }, h("div", { class: "ft", text: f.title }), h("div", { class: "fx", text: f.text }), h("div", { class: "fs" }, sourceLine(f.source, f.url))));
      });
      box.append(h("h3", { class: "sub", text: g[0] + " (" + g[1].length + ")" }), ul);
    });
    if (!a.findings.length) box.appendChild(h("p", { class: "note", text: "No finding against this tool's checks. Several of them are unverified (see Rules & settings), so this is not a promise PhilHealth will not return the claim." }));
    box.appendChild(h("p", { class: "note", text: S.state.notice }));
  }

  // ---------- filed to paid ----------
  var kindNames = { filed: "Filed", returned: "Return-to-hospital notice received", refiled: "Re-filed", paid: "Paid", denied: "Denied", correction: "Correction" };

  function drawTrail() {
    var sel = $("t-claim");
    var claims = S.state.claims;
    clear(sel);
    if (!claims.length) {
      sel.appendChild(h("option", { value: "", text: "— no claims yet —" }));
      clear($("t-status")).appendChild(h("p", { class: "empty", text: "Start a claim in the builder first." }));
      clear($("t-events"));
      return;
    }
    claims.forEach(function (c) { sel.appendChild(h("option", { value: c.id, text: c.id + " · " + (c.patient.replace(/^,\s*|,\s*$/g, "") || "no name") + " · " + c.status.state })); });
    if (!S.claim || !claims.some(function (c) { return c.id === S.claim; })) S.claim = claims[0].id;
    sel.value = S.claim;
    $("e-on").value = S.state.today; // today at the moment the form is drawn, never a stale page's
    $("e-on").max = S.state.today;
    api("GET", "api/claim?id=" + encodeURIComponent(S.claim)).then(function (v) { S.view = v; drawTrailFor(v); }).catch(fail);
  }
  $("t-claim").addEventListener("change", function () { S.claim = $("t-claim").value; drawTrail(); });

  function drawTrailFor(v) {
    var st = v.status, box = clear($("t-status"));
    var cls = st.state === "returned" || st.state === "denied" || v.statusError ? "bad" : st.state === "paid" && !st.shortfall ? "ok" : "warn";
    var card = h("div", { class: "verdict " + cls }, h("div", { class: "k", text: "Status, from replaying the trail" }), h("div", { class: "v", text: st.state }), h("div", { class: "sub", text: st.message }));
    if (st.state !== "draft") card.appendChild(h("div", { class: "sub", text: "Amount computed when last filed: " + pesos(st.expected) + (st.state === "paid" ? " · paid " + pesos(st.paid) : "") }));
    if (v.statusError) card.appendChild(h("div", { class: "sub", text: "The trail does not make sense: " + v.statusError }));
    if (st.state === "draft" && v.assessment.filingDue) card.appendChild(h("div", { class: "sub", text: "File by " + v.assessment.filingDue + "." + (v.assessment.canFile ? "" : " It cannot be recorded as filed yet: open it in the builder to see why.") }));
    box.appendChild(card);

    var voidedBy = {};
    v.claim.events.forEach(function (e) { if (e.kind === "correction") voidedBy[e.voids] = e.seq; });
    var ol = clear($("t-events"));
    if (!v.claim.events.length) ol.appendChild(h("li", { text: "Nothing recorded yet." }));
    v.claim.events.forEach(function (e) {
      var what = "#" + e.seq + " " + (kindNames[e.kind] || e.kind) + " on " + e.on;
      if (e.kind === "paid") what += " · " + pesos(e.amount);
      if (e.kind === "correction") what += " · voids entry #" + e.voids;
      if (e.snapshot) what += " · filed for " + pesos(e.snapshot.assessment.total);
      if (e.late) what += " · LATE: after the " + S.state.params.refileDays + "-day re-filing period";
      ol.appendChild(h("li", { class: voidedBy[e.seq] ? "voided" : "" },
        h("div", { class: "what", text: what }),
        e.ref ? h("div", { text: "Reference: " + e.ref }) : null,
        e.reason ? h("div", { text: "Reason: " + e.reason }) : null,
        voidedBy[e.seq] ? h("div", { text: "Voided by entry #" + voidedBy[e.seq] }) : null,
        h("div", { class: "when", text: "recorded " + e.recordedAt })));
    });
    var vs = $("e-voids");
    clear(vs).appendChild(h("option", { value: "0", text: "—" }));
    v.claim.events.forEach(function (e) { if (e.kind !== "correction" && !voidedBy[e.seq]) vs.appendChild(h("option", { value: String(e.seq), text: "#" + e.seq + " " + e.kind + " on " + e.on })); });
  }

  $("event-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!S.claim) return;
    var body = { kind: $("e-kind").value, on: $("e-on").value, ref: $("e-ref").value, reason: $("e-reason").value, amount: $("e-amount").value, voids: Number($("e-voids").value) };
    if (body.kind !== "paid") body.amount = "";
    api("POST", "api/event?id=" + encodeURIComponent(S.claim), body).then(function (v) {
      S.view = v; flash("Recorded on " + v.claim.id + ": " + v.status.message, v.status.refileLapsed ? "bad" : "ok");
      $("e-ref").value = ""; $("e-reason").value = ""; $("e-amount").value = "";
      load().then(drawTrail);
    }).catch(fail);
  });

  // ---------- case rates ----------
  function drawRates() {
    var rows = S.state.rates, box = clear($("rate-list"));
    var n = { ok: 0, todo: 0, gone: 0 };
    rows.forEach(function (r) { if (r.withdrawn) n.gone++; else if (r.confirmed && r.confirmed.amount === r.amount) n.ok++; else n.todo++; });
    clear($("rate-counts")).append(
      h("div", { class: "c green" }, h("div", { class: "n", text: String(n.ok) }), h("div", { class: "l", text: "Confirmed" })),
      h("div", { class: "c red" }, h("div", { class: "n", text: String(n.todo) }), h("div", { class: "l", text: "Not confirmed" })),
      h("div", { class: "c" }, h("div", { class: "n", text: String(n.gone) }), h("div", { class: "l", text: "Withdrawn" })));
    rows.forEach(function (r) {
      var ok = r.confirmed && r.confirmed.amount === r.amount;
      var chip = r.withdrawn ? h("span", { class: "chip", text: "withdrawn" }) : ok ? h("span", { class: "chip green", text: "confirmed" }) : h("span", { class: "chip red", text: "not confirmed" });
      var second = { "": "second-case share not known", no: "not as a second case rate", "50": "second case rate at 50%", "100": "second case rate in full" }[r.secondCaseRate];
      var facts = [
        "Applies to " + (r.levels && r.levels.length ? r.levels.map(function (l) { return levelNames[l] || l; }).join(", ") : "every facility level"),
        "admissions from " + r.from + (r.to ? " to " + r.to : ""),
        S.state.classes[r.class] || r.class, second];
      if (r.requiresIndication) facts.push("needs the ICD-10 indication");
      if (r.requiresCF4Detail) facts.push("needs a detailed CF4");
      if (r.hamaPaysSOA) facts.push("HAMA pays the SOA, capped");
      var item = h("div", { class: "item " + (r.withdrawn ? "gone" : ok ? "ok" : "bad") },
        h("div", { class: "top" }, h("span", { class: "t", text: r.id + " · " + r.codeType + " " + r.code + " — " + r.description }), chip, h("span", { class: "amt", text: pesos(r.amount) })),
        h("div", { class: "m", text: facts.join(" · ") }),
        h("div", { class: "m", text: "Source: " + r.circular + (r.section ? ", " + r.section : "") + (r.sourceUrl ? " — " + r.sourceUrl : "") }),
        r.indications && r.indications.length ? h("div", { class: "m", text: "Indications you accept: " + r.indications.join(", ") }) : (r.requiresIndication ? h("div", { class: "m", text: "No indication list: a claim under this code is reported \"pairing NOT checked\"." }) : null),
        ok ? h("div", { class: "m", text: "Confirmed on " + r.confirmed.on + " by " + r.confirmed.by + ", for admissions from " + r.confirmed.from }) : null,
        r.withdrawn ? h("div", { class: "m", text: "Withdrawn " + r.withdrawn.at + ": " + r.withdrawn.reason }) : null,
        r.note ? h("div", { class: "m", text: r.note }) : null);
      if (!r.withdrawn) item.appendChild(rateActions(r, ok));
      box.appendChild(item);
    });
  }

  function rateActions(r, ok) {
    var p = "ra-" + r.id + "-";
    var wrap = h("div");
    if (!ok) {
      var by = h("input", { type: "text", id: p + "by" }), from = h("input", { type: "date", id: p + "from" }), amt = h("input", { type: "text", id: p + "amt", inputmode: "decimal", placeholder: "re-type it from the circular" });
      wrap.appendChild(h("details", null, h("summary", { text: "Confirm this row" }),
        h("div", { class: "row3" },
          h("div", { class: "field" }, h("label", { "for": p + "amt", text: "Amount, PHP" }), h("div", { class: "inp" }, amt)),
          h("div", { class: "field" }, h("label", { "for": p + "from", text: "First admission date it applies to, from your copy" }), h("div", { class: "inp" }, from)),
          h("div", { class: "field" }, h("label", { "for": p + "by", text: "Checked by" }), h("div", { class: "inp" }, by))),
        h("button", { class: "btn primary", type: "button", text: "Confirm", onclick: function () {
          api("POST", "api/rate/confirm", { id: r.id, by: by.value, from: from.value, amount: amt.value }).then(function () { flash("Row " + r.id + " confirmed.", "ok"); load(); }).catch(fail);
        } })));
    }
    var ind = h("input", { type: "text", id: p + "ind", value: (r.indications || []).join(", "), placeholder: "O82, O32.1" });
    wrap.appendChild(h("details", null, h("summary", { text: "ICD-10 indications you accept with this code" }),
      h("p", { class: "hint", text: "Your own pairing rule, from what your PhilHealth office accepts. A three-character code covers its subcodes. Leave it empty and claims say the pairing was not checked." }),
      h("div", { class: "field" }, h("label", { "for": p + "ind", text: "Codes, separated by commas" }), h("div", { class: "inp" }, ind)),
      h("button", { class: "btn ghost", type: "button", text: "Save the list", onclick: function () {
        api("PUT", "api/rate/indications", { id: r.id, list: ind.value }).then(function () { flash("Indications for " + r.id + " saved.", "ok"); load(); }).catch(fail);
      } })));
    var why = h("input", { type: "text", id: p + "why" });
    wrap.appendChild(h("details", null, h("summary", { text: "Withdraw this row" }),
      h("p", { class: "hint", text: "A wrong figure is withdrawn, never edited: add the right row as a new one. Claims already filed keep the figure they were filed under." }),
      h("div", { class: "field" }, h("label", { "for": p + "why", text: "Why" }), h("div", { class: "inp" }, why)),
      h("button", { class: "btn ghost", type: "button", text: "Withdraw", onclick: function () {
        api("POST", "api/rate/withdraw", { id: r.id, reason: why.value }).then(function (res) {
          flash("Row " + r.id + " withdrawn." + (res.affected.length ? " These open claims relied on it and now have no amount for it: " + res.affected.join(", ") + "." : " No open claim relied on it."), res.affected.length ? "bad" : "ok");
          load();
        }).catch(fail);
      } })));
    return wrap;
  }

  $("rate-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var levels = [];
    document.querySelectorAll("[data-level]").forEach(function (b) { if (b.checked) levels.push(b.dataset.level); });
    var body = { codeType: $("r-type").value, code: $("r-code").value, description: $("r-desc").value, amountText: $("r-amount").value,
      levels: levels, from: $("r-from").value, to: $("r-to").value, circular: $("r-circ").value, section: $("r-sec").value,
      sourceUrl: $("r-url").value, class: $("r-class").value, secondCaseRate: $("r-second").value,
      requiresIndication: $("r-ind").checked, requiresCF4Detail: $("r-cf4").checked, hamaPaysSOA: $("r-hama").checked, indicationsText: "" };
    api("POST", "api/rate", body).then(function (row) {
      flash("Added row " + row.id + ", not yet confirmed: confirm it below before claims can be filed against it.", "ok");
      $("rate-form").reset(); load();
    }).catch(fail);
  });

  // ---------- rules and settings ----------
  var paramFields = { "p-filing": "filingDays", "p-refile": "refileDays", "p-esoa": "esoaXmlFrom", "p-cf5": "cf5From", "p-tpct": "tapatPercent",
    "p-tfrom": "tapatFrom", "p-tto": "tapatTo", "p-spr": "sprMonths", "p-win": "sprWindow", "p-retro": "retroMinMonths" };
  function drawRules() {
    var tb = clear(document.querySelector("#req-table tbody"));
    S.state.requirements.forEach(function (r) {
      tb.appendChild(h("tr", null,
        h("td", { "data-label": "Check", text: r.title }),
        h("td", { "data-label": "Blocks filing", text: r.severity === "block" ? "yes" : "no, a warning" }),
        h("td", { "data-label": "Source" }, sourceLine(r.source, r.url))));
    });
    var p = S.state.params;
    Object.keys(paramFields).forEach(function (id) { $(id).value = p[paramFields[id]]; });
    $("fa-name").value = S.state.facility.name || "";
    $("fa-accr").value = S.state.facility.accreditation || "";
  }
  function readParams(src) {
    var out = {};
    Object.keys(paramFields).forEach(function (id) {
      var k = paramFields[id], el = $(id);
      out[k] = src ? src[k] : (el.type === "number" ? Number(el.value) : el.value);
    });
    return out;
  }
  $("params-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/settings", { params: readParams() }).then(function (st) { S.state = st; drawAll(); flash("Rule figures saved. Claims already filed keep the figures they were filed under.", "ok"); }).catch(fail);
  });
  $("params-reset").addEventListener("click", function () {
    api("PUT", "api/settings", { params: readParams(S.state.defaults) }).then(function (st) { S.state = st; drawAll(); flash("Rule figures set back to those read on 29 December 2026.", "ok"); }).catch(fail);
  });
  $("facility-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/settings", { facility: { name: $("fa-name").value, level: $("fa-level").value, accreditation: $("fa-accr").value } })
      .then(function (st) { S.state = st; drawAll(); flash("Facility defaults saved; they fill in new claims.", "ok"); }).catch(fail);
  });

  load().then(function () { fillForm(null); drawResult(null); });
})();
