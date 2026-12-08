/* Per-Brand Cloud-Kitchen P&L — the local interface.
 *
 * Every calculation lives in the Go package behind /api; this file reads the
 * answers and draws them. Amounts travel as integer minor units (paise or
 * centavos) and typed amounts are parsed from their text, never through a
 * float. Everything is built with createElement and textContent: a brand name
 * is whatever the owner typed, and it goes into the page as text. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* An exact decimal with up to two places, as integer minor units. */
  function parseMinor(raw, what) {
    var s = String(raw).replace(/[₹₱,\s_]/g, "").replace(/^(Rs\.?|PHP|INR)/i, "");
    if (s === "") return 0;
    var m = /^([+-]?)(\d*)(?:\.(\d{0,2}))?$/.exec(s);
    if (!m || (m[2] === "" && !m[3])) throw new Error((what || "An amount") + ": \"" + raw + "\" is not an amount with at most two decimals");
    var whole = m[2] === "" ? 0 : parseInt(m[2], 10);
    var frac = parseInt(((m[3] || "") + "00").slice(0, 2), 10);
    var v = whole * 100 + frac;
    if (!Number.isSafeInteger(v)) throw new Error((what || "An amount") + " is too large");
    return m[1] === "-" ? -v : v;
  }
  function plain(minor) {
    var neg = minor < 0, v = Math.abs(minor);
    var cents = String(v % 100);
    return (neg ? "-" : "") + Math.floor(v / 100) + "." + (cents.length < 2 ? "0" + cents : cents);
  }
  function parseCount(raw, what) {
    var s = String(raw).replace(/[,\s]/g, "");
    if (s === "") return 0;
    if (!/^\d+$/.test(s)) throw new Error(what + ": \"" + raw + "\" is not a whole number");
    return parseInt(s, 10);
  }

  var state = null;      // last /api/state
  var report = null;     // last report shown
  var draft = null;      // the month being edited

  function currency() { return (state && state.kitchen.currency) || "INR"; }
  /* Display only: the figure was worked out exactly on the server. */
  function money(minor) {
    var c = currency();
    return new Intl.NumberFormat(c === "PHP" ? "en-PH" : "en-IN", { style: "currency", currency: c }).format(minor / 100);
  }
  function pct(bp) { return plain(bp) + "%"; }
  function brandName(id) {
    var b = state.kitchen.brands.filter(function (x) { return x.id === id; })[0];
    return b ? b.name : id;
  }
  function selectedPeriod() { return byId("month").value; }
  var verdictLabel = { keep: "Keep", fix: "Fix, don't kill", kill: "Kill candidate", idle: "No sales" };

  /* ---------- tabs ---------- */

  var tabs = document.querySelectorAll("[data-tab]");
  function showTab(name) {
    tabs.forEach(function (b) { b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name)); });
    document.querySelectorAll("[data-panel]").forEach(function (p) { p.hidden = p.getAttribute("data-panel") !== name; });
    if (name === "trend") loadTrend();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { flash(""); showTab(b.getAttribute("data-tab")); }); });

  /* ---------- state ---------- */

  function loadState(keepPeriod) {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      byId("kitchen-name").value = s.kitchen.name;
      byId("currency").value = s.kitchen.currency;
      byId("example-card").hidden = s.kitchen.brands.length > 0 || s.kitchen.months.length > 0;
      var select = byId("month");
      var want = keepPeriod || select.value;
      clear(select);
      var months = s.kitchen.months.slice().reverse();
      months.forEach(function (m) { select.appendChild(el("option", null, m.period)).value = m.period; });
      if (want && months.some(function (m) { return m.period === want; })) select.value = want;
      if (!byId("new-month").value) byId("new-month").value = nextPeriod(months.length ? months[0].period : null);
      renderBrands();
      loadMonth();
    });
  }

  function nextPeriod(p) {
    var d = new Date();
    var y = d.getFullYear(), m = d.getMonth() + 1;
    if (p) { y = parseInt(p.slice(0, 4), 10); m = parseInt(p.slice(5), 10) + 1; if (m > 12) { m = 1; y++; } }
    return y + "-" + (m < 10 ? "0" + m : m);
  }

  function loadMonth() {
    var period = selectedPeriod();
    var monthData = state.kitchen.months.filter(function (m) { return m.period === period; })[0];
    draft = monthData ? JSON.parse(JSON.stringify(monthData)) : null;
    renderEntries();
    if (!period) { report = null; renderReport(); return; }
    api("GET", "/api/report?period=" + encodeURIComponent(period)).then(function (r) { report = r; renderReport(); }).catch(fail);
  }
  byId("month").addEventListener("change", function () { flash(""); loadMonth(); });

  /* ---------- report ---------- */

  function renderReport() {
    var box = byId("report");
    clear(box);
    if (!report) {
      box.appendChild(el("p", "empty", state.kitchen.brands.length
        ? "No months yet. Start one above, then enter its figures."
        : "No brands yet. Add your brands under Brands & settings — or load the example kitchen there to see how it works."));
      return;
    }
    if (!report.lines.length) { box.appendChild(el("p", "empty", "This month has no brands yet. Add them under Enter figures.")); return; }

    var total = el("div", "result-primary kitchen-total");
    total.appendChild(el("div", "k", (report.kitchen || "Whole kitchen") + " · " + report.period));
    total.appendChild(el("div", "v", money(report.kitchenProfit)));
    total.appendChild(el("div", "sub", "kitchen profit after every shared cost · " + money(report.sharedCosts) + " of shared costs across " + report.lines.length + " brands"));
    box.appendChild(total);

    if (report.warnings.length) {
      var wl = el("ul", "warnlist");
      report.warnings.forEach(function (w) { wl.appendChild(el("li", null, w)); });
      box.appendChild(wl);
    }

    var cards = el("div", "verdicts");
    report.lines.forEach(function (l) {
      var c = el("div", "vcard " + l.verdict);
      var h = el("h3", null, l.name);
      h.appendChild(el("span", "chip " + l.verdict, verdictLabel[l.verdict] || l.verdict));
      c.appendChild(h);
      c.appendChild(el("div", "k", "Net profit, fully loaded"));
      c.appendChild(el("div", "big" + (l.netProfit < 0 ? " neg" : ""), money(l.netProfit)));
      c.appendChild(el("div", "k", "Brand margin (what the kitchen loses without it): " + money(l.brandMargin)));
      c.appendChild(el("p", null, l.reason));
      if (l.ifDropped) {
        var d = el("div", "drop");
        d.appendChild(el("div", null, "Without it, kitchen profit would be " + money(l.ifDropped.kitchenProfit) +
          " (" + (l.ifDropped.change >= 0 ? "+" : "") + money(l.ifDropped.change) + ")."));
        var ul = el("ul");
        l.ifDropped.absorbed.forEach(function (a) {
          ul.appendChild(el("li", null, a.name + " takes on " + money(a.extraShared) + " more, ending at " + money(a.netProfitNow)));
        });
        d.appendChild(ul);
        c.appendChild(d);
      }
      cards.appendChild(c);
    });
    box.appendChild(cards);

    box.appendChild(el("h3", "sub", "Profit and loss by brand"));
    var wrap = el("div", "tablewrap");
    var t = el("table", "breakdown pnl");
    var head = el("tr");
    head.appendChild(el("th", null, ""));
    report.lines.forEach(function (l) { head.appendChild(el("th", "num", l.name)); });
    head.appendChild(el("th", "num", "Kitchen"));
    t.appendChild(el("thead")).appendChild(head);
    var body = el("tbody");
    var cols = report.lines.concat([report.total]);
    function row(label, key, opts) {
      opts = opts || {};
      var tr = el("tr", opts.cls || "");
      tr.appendChild(el("td", "label", label));
      cols.forEach(function (l, i) {
        var v = typeof key === "function" ? key(l, i === cols.length - 1) : l[key];
        var shown = opts.neg && v ? -v : v;
        var td = el("td", "num", opts.fmt ? opts.fmt(v) : money(shown));
        if (!opts.fmt && shown < 0) td.className += " neg";
        tr.appendChild(td);
      });
      body.appendChild(tr);
    }
    var count = function (v) { return String(v); };
    row("Orders", "orders", { fmt: count });
    row("Gross sales", "gross");
    row("Discounts the brand funded", "discount", { neg: true, cls: "indent" });
    row("Aggregator commission", "commission", { neg: true, cls: "indent" });
    row("Other aggregator fees", "otherFees", { neg: true, cls: "indent" });
    row("Deductions as share of gross", "deductionRate", { fmt: pct, cls: "indent" });
    row("Net revenue", "netRevenue", { cls: "head" });
    row("Food cost", "foodCost", { neg: true, cls: "indent" });
    row("Packaging", "packaging", { neg: true, cls: "indent" });
    row("Other direct costs", "otherDirect", { neg: true, cls: "indent" });
    row("Contribution", "contribution", { cls: "head" });
    row("Avoidable shared costs", "avoidableShared", { neg: true, cls: "indent" });
    row("Brand margin — the keep/kill number", "brandMargin", { cls: "head" });
    row("Fixed shared costs", "fixedShared", { neg: true, cls: "indent" });
    if (report.unallocated) {
      row("Shared costs that could not be allocated", function (l, isTotal) { return isTotal ? -report.unallocated : 0; }, { cls: "indent" });
    }
    row("Net profit", "netProfit", { cls: "total" });
    row("Net profit per order", "profitPerOrder", { cls: "sub" });
    t.appendChild(body);
    wrap.appendChild(t);
    box.appendChild(wrap);

    box.appendChild(el("h3", "sub", "How the shared costs were split"));
    var aw = el("div", "tablewrap");
    var at = el("table", "breakdown pnl");
    var ah = el("tr");
    ah.appendChild(el("th", null, "Shared cost"));
    ah.appendChild(el("th", null, "Driver"));
    report.lines.forEach(function (l) { ah.appendChild(el("th", "num", l.name)); });
    at.appendChild(el("thead")).appendChild(ah);
    var ab = el("tbody");
    var pools = report.lines[0].allocations || [];
    var driverLabels = {};
    state.drivers.forEach(function (d) { driverLabels[d.code] = d.label; });
    pools.forEach(function (p, i) {
      var tr = el("tr");
      tr.appendChild(el("td", "label", p.pool + (p.avoidable ? " (avoidable)" : "")));
      tr.appendChild(el("td", "label", driverLabels[p.driver] || p.driver));
      report.lines.forEach(function (l) {
        var a = l.allocations[i];
        tr.appendChild(el("td", "num", money(a.share) + " · " + pct(a.percent)));
      });
      ab.appendChild(tr);
    });
    if (!pools.length) ab.appendChild(el("tr")).appendChild(el("td", "label", "No shared costs were allocated this month."));
    at.appendChild(ab);
    aw.appendChild(at);
    box.appendChild(aw);

    var btns = el("div", "btnrow");
    var dl = el("a", "btn ghost", "Download as CSV");
    dl.href = "/api/report.csv?period=" + encodeURIComponent(report.period);
    btns.appendChild(dl);
    box.appendChild(btns);
  }

  /* ---------- entry forms ---------- */

  function textInput(value, label, onChange) {
    var i = el("input");
    i.type = "text";
    i.value = value;
    i.setAttribute("aria-label", label);
    i.inputMode = "decimal";
    i.addEventListener("change", function () { onChange(i.value); });
    return i;
  }

  /* Each field is parsed on save, so a typo surfaces once with its name. */
  var pending = [];
  function bind(obj, key, kind, label) {
    var shown = kind === "count" ? String(obj[key] || 0) : plain(obj[key] || 0);
    var input = textInput(shown, label, function () {});
    pending.push(function () {
      obj[key] = kind === "count" ? parseCount(input.value, label) : parseMinor(input.value, label);
    });
    return input;
  }

  function renderEntries() {
    var box = byId("entries");
    clear(box);
    pending = [];
    var pools = byId("pools");
    clear(pools);
    var addSel = byId("add-brand-select");
    clear(addSel);
    var enterControls = [byId("add-brand-to-month"), byId("add-pool"), byId("save-month"), byId("delete-month"), addSel];
    enterControls.forEach(function (c) { c.disabled = !draft; });
    addSel.parentNode.hidden = !draft;
    if (!draft) { box.appendChild(el("p", "empty", "Start a month above first.")); return; }

    draft.entries.forEach(function (e, ei) {
      var name = brandName(e.brandId);
      var fs = el("fieldset", "entry");
      fs.appendChild(el("legend", null, name));
      var r4 = el("div", "row4");
      [["prepMinutes", "count", "Prep minutes this month"], ["foodCost", "money", "Food cost"], ["packaging", "money", "Packaging"], ["otherDirect", "money", "Other direct costs"]].forEach(function (f) {
        var field = el("div", "field");
        var lab = el("label", null, f[2]);
        var input = bind(e, f[0], f[1], name + ": " + f[2]);
        input.id = "e" + ei + "-" + f[0];
        lab.htmlFor = input.id;
        field.appendChild(lab);
        field.appendChild(input);
        r4.appendChild(field);
      });
      fs.appendChild(r4);

      var tw = el("div", "tablewrap");
      var t = el("table", "breakdown lines");
      var hr = el("tr");
      ["Channel", "Orders", "Gross sales", "Discount funded", "Commission %", "On gross?", "Other fees", ""].forEach(function (h) { hr.appendChild(el("th", null, h)); });
      t.appendChild(el("thead")).appendChild(hr);
      var tb = el("tbody");
      e.sales.forEach(function (s, si) {
        var tr = el("tr");
        var lbl = name + ", line " + (si + 1) + ": ";
        var ch = textInput(s.channel, lbl + "channel", function (v) { s.channel = v; });
        ch.inputMode = "text";
        tr.appendChild(el("td")).appendChild(ch);
        tr.appendChild(el("td")).appendChild(bind(s, "orders", "count", lbl + "orders"));
        tr.appendChild(el("td")).appendChild(bind(s, "gross", "money", lbl + "gross sales"));
        tr.appendChild(el("td")).appendChild(bind(s, "discount", "money", lbl + "discount"));
        tr.appendChild(el("td")).appendChild(bind(s, "commissionRate", "money", lbl + "commission %"));
        var og = el("input");
        og.type = "checkbox";
        og.checked = !!s.commissionOnGross;
        og.setAttribute("aria-label", lbl + "commission charged on gross, before discount");
        og.addEventListener("change", function () { s.commissionOnGross = og.checked; });
        tr.appendChild(el("td")).appendChild(og);
        tr.appendChild(el("td")).appendChild(bind(s, "otherFees", "money", lbl + "other fees"));
        var rm = el("button", "mini", "Remove");
        rm.type = "button";
        rm.setAttribute("aria-label", "Remove " + lbl.replace(/: $/, ""));
        rm.addEventListener("click", function () { collect(false); e.sales.splice(si, 1); renderEntries(); });
        tr.appendChild(el("td")).appendChild(rm);
        tb.appendChild(tr);
      });
      t.appendChild(tb);
      tw.appendChild(t);
      fs.appendChild(tw);

      var row = el("div", "btnrow");
      var add = el("button", "mini add", "Add channel");
      add.type = "button";
      add.addEventListener("click", function () {
        collect(false);
        var last = e.sales[e.sales.length - 1];
        e.sales.push({ channel: "", orders: 0, gross: 0, discount: 0, commissionRate: last ? last.commissionRate : 0, commissionOnGross: false, otherFees: 0 });
        renderEntries();
      });
      row.appendChild(add);
      var drop = el("button", "mini", "Remove brand from this month");
      drop.type = "button";
      drop.addEventListener("click", function () {
        collect(false);
        draft.entries.splice(ei, 1);
        draft.pools.forEach(function (p) { if (p.weights) delete p.weights[e.brandId]; });
        renderEntries();
      });
      row.appendChild(drop);
      fs.appendChild(row);
      box.appendChild(fs);
    });
    if (!draft.entries.length) box.appendChild(el("p", "empty", "No brands in this month yet."));

    var inMonth = draft.entries.map(function (e) { return e.brandId; });
    state.kitchen.brands.forEach(function (b) {
      if (inMonth.indexOf(b.id) < 0) addSel.appendChild(el("option", null, b.name)).value = b.id;
    });
    addSel.parentNode.hidden = !addSel.options.length;

    var ph = el("tr");
    ["Shared cost", "Amount", "Split by", "Avoidable?", ""].forEach(function (h) { ph.appendChild(el("th", null, h)); });
    pools.appendChild(el("thead")).appendChild(ph);
    var pb = el("tbody");
    draft.pools.forEach(function (p, pi) {
      var tr = el("tr");
      var lbl = "Shared cost " + (pi + 1) + ": ";
      var nm = textInput(p.name, lbl + "name", function (v) { p.name = v; });
      nm.inputMode = "text";
      tr.appendChild(el("td")).appendChild(nm);
      tr.appendChild(el("td")).appendChild(bind(p, "amount", "money", (p.name || lbl) + " amount"));
      var td = el("td");
      var sel = el("select");
      sel.setAttribute("aria-label", lbl + "driver");
      state.drivers.forEach(function (d) { sel.appendChild(el("option", null, d.label)).value = d.code; });
      sel.value = p.driver;
      sel.addEventListener("change", function () { collect(false); p.driver = sel.value; renderEntries(); });
      td.appendChild(sel);
      if (p.driver === "manual") {
        p.weights = p.weights || {};
        var ws = el("div", "weights");
        draft.entries.forEach(function (e) {
          var wl = el("label", null, brandName(e.brandId));
          wl.appendChild(bind(p.weights, e.brandId, "count", (p.name || lbl) + " weight for " + brandName(e.brandId)));
          ws.appendChild(wl);
        });
        td.appendChild(ws);
      }
      tr.appendChild(td);
      var av = el("input");
      av.type = "checkbox";
      av.checked = !!p.avoidable;
      av.setAttribute("aria-label", lbl + "avoidable if a brand closes");
      av.addEventListener("change", function () { p.avoidable = av.checked; });
      tr.appendChild(el("td")).appendChild(av);
      var rm = el("button", "mini", "Remove");
      rm.type = "button";
      rm.setAttribute("aria-label", "Remove " + (p.name || "shared cost " + (pi + 1)));
      rm.addEventListener("click", function () { collect(false); draft.pools.splice(pi, 1); renderEntries(); });
      tr.appendChild(el("td")).appendChild(rm);
      pb.appendChild(tr);
    });
    pools.appendChild(pb);
  }

  /* Pull typed values into the draft. When strict, a bad value stops the save. */
  function collect(strict) {
    var firstError = null;
    pending.forEach(function (f) { try { f(); } catch (err) { if (!firstError) firstError = err; } });
    if (firstError && strict) throw firstError;
  }

  byId("add-brand-to-month").addEventListener("click", function () {
    var id = byId("add-brand-select").value;
    if (!id || !draft) return;
    collect(false);
    draft.entries.push({ brandId: id, prepMinutes: 0, foodCost: 0, packaging: 0, otherDirect: 0, sales: [{ channel: "", orders: 0, gross: 0, discount: 0, commissionRate: 0, commissionOnGross: false, otherFees: 0 }] });
    renderEntries();
  });
  byId("add-pool").addEventListener("click", function () {
    if (!draft) return;
    collect(false);
    draft.pools.push({ name: "", amount: 0, driver: "orders", avoidable: false });
    renderEntries();
  });
  byId("save-month").addEventListener("click", function () {
    if (!draft) return;
    try { collect(true); } catch (err) { fail(err); return; }
    draft.pools.forEach(function (p) { if (p.driver !== "manual") delete p.weights; });
    api("PUT", "/api/month", draft).then(function (r) {
      report = r;
      flash("Saved " + draft.period + ".", "ok");
      return loadState(draft.period);
    }).catch(fail);
  });
  byId("delete-month").addEventListener("click", function () {
    if (!draft || !window.confirm("Delete every figure for " + draft.period + "? This cannot be undone.")) return;
    api("DELETE", "/api/month?period=" + encodeURIComponent(draft.period)).then(function () {
      flash("Deleted " + draft.period + ".", "ok");
      byId("month").value = "";
      return loadState();
    }).catch(fail);
  });
  byId("start-month").addEventListener("click", function () {
    var to = byId("new-month").value;
    if (!to) { fail("Pick a month to start."); return; }
    var from = selectedPeriod();
    api("POST", "/api/month/start?to=" + encodeURIComponent(to) + (from ? "&from=" + encodeURIComponent(from) : "")).then(function () {
      flash("Started " + to + (from ? " from " + from : "") + ". Enter its figures, then save.", "ok");
      byId("new-month").value = nextPeriod(to);
      return loadState(to).then(function () { showTab("enter"); });
    }).catch(fail);
  });

  /* ---------- trend ---------- */

  function loadTrend() {
    var box = byId("trend");
    api("GET", "/api/trend").then(function (tr) {
      clear(box);
      if (tr.warning) box.appendChild(el("p", "warnlist")).appendChild(el("span", null, tr.warning));
      if (!tr.periods.length) { box.appendChild(el("p", "empty", "No months yet.")); return; }
      var wrap = el("div", "tablewrap");
      var t = el("table", "breakdown pnl trend");
      var h = el("tr");
      h.appendChild(el("th", null, "Brand"));
      tr.periods.forEach(function (p) { h.appendChild(el("th", "num", p)); });
      h.appendChild(el("th", "num", "Total margin"));
      h.appendChild(el("th", "num", "Total profit"));
      h.appendChild(el("th", null, "Kill months"));
      t.appendChild(el("thead")).appendChild(h);
      var b = el("tbody");
      tr.rows.forEach(function (row) {
        var r = el("tr");
        r.appendChild(el("td", "label", row.name));
        row.cells.forEach(function (c) {
          var td = el("td", "num" + (c.traded && c.netProfit < 0 ? " neg" : ""), c.traded ? money(c.netProfit) : "—");
          if (c.traded && c.verdict !== "keep") td.appendChild(el("span", "chip " + c.verdict, verdictLabel[c.verdict] || c.verdict));
          r.appendChild(td);
        });
        r.appendChild(el("td", "num" + (row.totalMargin < 0 ? " neg" : ""), money(row.totalMargin)));
        r.appendChild(el("td", "num" + (row.totalProfit < 0 ? " neg" : ""), money(row.totalProfit)));
        r.appendChild(el("td", "label", row.killMonths + " of " + row.traded + (row.streak > 1 ? " · last " + row.streak + " in a row" : "")));
        b.appendChild(r);
      });
      var k = el("tr", "total");
      k.appendChild(el("td", "label", "Whole kitchen"));
      tr.kitchenProfit.forEach(function (v) { k.appendChild(el("td", "num" + (v < 0 ? " neg" : ""), money(v))); });
      k.appendChild(el("td"));
      k.appendChild(el("td"));
      k.appendChild(el("td"));
      b.appendChild(k);
      t.appendChild(b);
      wrap.appendChild(t);
      box.appendChild(wrap);
    }).catch(fail);
  }

  /* ---------- settings ---------- */

  function renderBrands() {
    var list = byId("brands");
    clear(list);
    state.kitchen.brands.forEach(function (b) {
      var li = el("li");
      var input = el("input");
      input.type = "text";
      input.value = b.name;
      input.maxLength = 80;
      input.setAttribute("aria-label", "Name of " + b.name);
      li.appendChild(input);
      var save = el("button", "mini add", "Rename");
      save.type = "button";
      save.addEventListener("click", function () {
        api("PUT", "/api/brand", { id: b.id, name: input.value }).then(function () { flash("Renamed.", "ok"); return loadState(); }).catch(fail);
      });
      li.appendChild(save);
      var del = el("button", "mini", "Delete");
      del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete the brand " + b.name + "?")) return;
        api("DELETE", "/api/brand?id=" + encodeURIComponent(b.id)).then(function () { flash("Deleted.", "ok"); return loadState(); }).catch(fail);
      });
      li.appendChild(del);
      list.appendChild(li);
    });
    if (!state.kitchen.brands.length) list.appendChild(el("li", "empty", "No brands yet."));
  }

  byId("add-brand").addEventListener("click", function () {
    var name = byId("new-brand").value;
    api("PUT", "/api/brand", { name: name }).then(function (b) {
      byId("new-brand").value = "";
      flash("Added " + b.name + ".", "ok");
      return loadState();
    }).catch(fail);
  });
  byId("save-kitchen").addEventListener("click", function () {
    api("PUT", "/api/kitchen", { name: byId("kitchen-name").value, currency: byId("currency").value })
      .then(function () { flash("Saved.", "ok"); return loadState(); }).catch(fail);
  });
  byId("load-example").addEventListener("click", function () {
    api("POST", "/api/example").then(function () {
      flash("Loaded the example kitchen. Every figure in it is invented.", "ok");
      return loadState().then(function () { showTab("report"); });
    }).catch(fail);
  });

  loadState().catch(fail);
})();
