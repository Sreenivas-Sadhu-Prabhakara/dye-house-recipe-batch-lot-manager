/* Dye House Recipe & Batch-Lot Manager — the local interface.
 *
 * Every calculation lives in the Go package behind /api: scaling, costing,
 * colour difference, deviations. This file draws the answers and works
 * nothing out itself. Everything is built with createElement and textContent,
 * so a recipe note goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function byId(id) { return document.getElementById(id); }
  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }
  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      if (params[k] === undefined || params[k] === null || params[k] === "") return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(params[k]));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }
  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      return res.json().then(function (payload) {
        if (!res.ok) throw new Error((payload && payload.error) || ("the tool returned " + res.status));
        return payload;
      });
    });
  }
  function swatch(hex, big) {
    var s = el("span", "swatch" + (big ? " big" : ""));
    if (hex) s.style.backgroundColor = hex; // CSSOM, not a style attribute
    s.title = hex || "no colour on record";
    return s;
  }
  function row(cells, className) {
    var tr = el("tr", className);
    cells.forEach(function (c) {
      var td = el("td", c && c.cls);
      if (c && c.node) td.appendChild(c.node);
      else if (c && c.nodes) c.nodes.forEach(function (n) { td.appendChild(n); });
      else td.textContent = c && c.text !== undefined ? c.text : (c === null || c === undefined ? "" : c);
      tr.appendChild(td);
    });
    return tr;
  }
  function head(table, labels) {
    clear(table);
    var thead = el("thead"), tr = el("tr");
    labels.forEach(function (l) { tr.appendChild(el("th", l.charAt(0) === "#" ? "num" : "", l.replace(/^#/, ""))); });
    thead.appendChild(tr);
    table.appendChild(thead);
    var tbody = el("tbody");
    table.appendChild(tbody);
    return tbody;
  }
  function button(label, onClick, cls) {
    var b = el("button", cls, label);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }
  function input(value, placeholder, mode) {
    var i = el("input");
    i.type = "text";
    if (mode) i.inputMode = mode;
    i.value = value === undefined || value === null ? "" : value;
    if (placeholder) i.placeholder = placeholder;
    return i;
  }
  function option(select, value, label, selected) {
    var o = el("option", null, label);
    o.value = value;
    if (selected) o.selected = true;
    select.appendChild(o);
  }
  function unitLabel(u) { return u === "gpl" ? "g/L" : "% owf"; }
  function money(v) { return (state && state.settings.currency === "PHP" ? "₱" : "₹") + " " + v; }
  function chip(text, colour) { return el("span", "chip " + (colour || ""), text); }
  function statusChip(s) {
    return chip(s, { approved: "green", rejected: "red", dyed: "amber" }[s] || "");
  }
  function labFrom(l, a, b) {
    var vals = [l, a, b].map(function (x) { return String(x).trim(); });
    if (vals.every(function (v) { return v === ""; })) return null;
    if (vals.some(function (v) { return v === "" || isNaN(Number(v)); })) throw new Error("give all three of L*, a* and b* as numbers, or none");
    return { l: Number(vals[0]), a: Number(vals[1]), b: Number(vals[2]) };
  }

  /* ---------- state ---------- */

  var state = null;
  var editingCode = null;

  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("business").textContent = s.settings.business || "";
      byId("datafile").textContent = s.dataFile;
      byId("ch-taxlabel").textContent = s.settings.taxLabel;
      renderRecipes();
      renderRecipeSelect();
      renderLots();
      renderChemicals();
      fillSettings();
    }).catch(fail);
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { flash(""); showTab(b.getAttribute("data-tab")); });
  });

  /* ---------- find a shade ---------- */

  function runSearch() {
    var params = { q: byId("s-q").value, substrate: byId("s-sub").value };
    try {
      var lab = labFrom(byId("s-l").value, byId("s-a").value, byId("s-b").value);
      if (lab) { params.l = lab.l; params.a = lab.a; params.b = lab.b; }
      else if (byId("s-usehex").checked) params.hex = byId("s-hex").value;
    } catch (e) { fail(e); return; }
    api("GET", "/api/search" + query(params)).then(function (res) {
      flash("");
      var box = byId("s-results");
      clear(box);
      if (!res.hits.length) { box.appendChild(el("p", "empty", "No recipe matches.")); return; }
      var table = el("table", "breakdown grid");
      var body = head(table, ["", "Recipe", "Buyer / card", "Substrate", "#ΔE00", "Closest record", "#Lots", "#Right first time", ""]);
      res.hits.forEach(function (h) {
        var de = h.deltaE === null ? "—" : (h.approximate ? "≈ " : "") + h.deltaE.toFixed(2);
        body.appendChild(row([
          { node: swatch(h.hex) },
          { nodes: [el("strong", null, h.code + " v" + h.version), el("span", "sub2", h.name)] },
          { nodes: [document.createTextNode(h.buyer || "—"), el("span", "sub2", h.shadeCard)] },
          (h.substrate || "") + (h.dyeClass ? " · " + h.dyeClass : ""),
          { text: de, cls: "num" },
          h.basis || "no colour recorded",
          { text: h.stats.lots, cls: "num" },
          { text: h.stats.assessed ? h.stats.rftPct + " %" : "—", cls: "num" },
          { node: button("Batch card", function () { pickRecipe(h.code); }) }
        ]));
      });
      var wrap = el("div", "tablewrap");
      wrap.appendChild(table);
      box.appendChild(wrap);
      box.appendChild(el("p", "note", "ΔE00 is CIEDE2000 against the recipe's standard or any approved lot of it, whichever is closer. ≈ means one side was a screen colour, not a measurement; confirm on fabric under the buyer's light source before you commit a lot."));
    }).catch(fail);
  }
  byId("s-run").addEventListener("click", runSearch);
  byId("s-hex").addEventListener("input", function () { byId("s-usehex").checked = true; });
  byId("s-clear").addEventListener("click", function () {
    ["s-l", "s-a", "s-b", "s-q", "s-sub"].forEach(function (id) { byId(id).value = ""; });
    byId("s-usehex").checked = false;
    clear(byId("s-results"));
  });

  /* ---------- recipes ---------- */

  function renderRecipes() {
    var body = head(byId("r-table"), ["", "Recipe", "Substrate", "#Ver.", "#Lots", "#RFT", "#Mean ΔE00", "Checks", ""]);
    if (!state.recipes.length) {
      body.appendChild(row([{ text: "No recipes yet. Add your dyes and auxiliaries first, then a recipe below.", cls: "empty" }]));
      return;
    }
    state.recipes.forEach(function (r) {
      var blocks = r.findings.filter(function (f) { return f.severity === "block"; }).length;
      var checks = blocks ? chip(blocks + " blocked", "red") : r.findings.length ? chip(r.findings.length + " to check", "amber") : chip("clear", "green");
      checks.title = r.findings.map(function (f) { return f.message; }).join("\n");
      body.appendChild(row([
        { node: swatch(r.swatch || null) },
        { nodes: [el("strong", null, r.code), el("span", "sub2", r.name + (r.buyer ? " · " + r.buyer : "") + (r.shadeCard ? " · " + r.shadeCard : ""))] },
        (r.substrate || "") + (r.dyeClass ? " · " + r.dyeClass : ""),
        { text: r.version, cls: "num" },
        { text: r.stats.lots, cls: "num" },
        { text: r.stats.assessed ? r.stats.rftPct + " %" : "—", cls: "num" },
        { text: r.stats.meanDeltaE === null ? "—" : r.stats.meanDeltaE.toFixed(2), cls: "num" },
        { node: checks },
        { nodes: [button("Edit", function () { editRecipe(r); }), button("Card", function () { pickRecipe(r.code); }),
          button("Delete", function () { deleteRecipe(r.code); }, "danger")] }
      ], blocks ? "bad" : ""));
    });
  }

  function lineRow(line) {
    var wrap = el("div", "rowedit");
    var sel = el("select");
    state.chemicals.forEach(function (c) { option(sel, c.id, c.name + " (" + c.kind + ")", line && line.chemical === c.id); });
    var amt = input(line ? line.amount : "", "2.5", "decimal");
    var unit = el("select");
    option(unit, "owf", "% owf", !line || line.unit === "owf");
    option(unit, "gpl", "g/L", line && line.unit === "gpl");
    if (!line) {
      sel.addEventListener("change", function () {
        var c = state.chemicals.filter(function (x) { return x.id === sel.value; })[0];
        if (c) unit.value = c.kind === "dye" ? "owf" : "gpl";
      });
    }
    wrap.appendChild(sel); wrap.appendChild(amt); wrap.appendChild(unit);
    wrap.appendChild(button("Remove", function () { wrap.remove(); }, "danger"));
    wrap.read = function () { return { chemical: sel.value, amount: amt.value.trim(), unit: unit.value }; };
    byId("r-lines").appendChild(wrap);
  }
  function stepRow(step) {
    var wrap = el("div", "rowedit steps");
    var name = input(step ? step.name : "", "Exhaust");
    var temp = input(step ? step.tempC : "", "°C", "numeric");
    var mins = input(step ? step.minutes : "", "minutes", "numeric");
    var ph = input(step && step.ph !== "0" ? step.ph : "", "pH", "decimal");
    [name, temp, mins, ph].forEach(function (i) { wrap.appendChild(i); });
    wrap.appendChild(button("Remove", function () { wrap.remove(); }, "danger"));
    wrap.read = function () {
      return { name: name.value.trim(), tempC: parseInt(temp.value, 10) || 0, minutes: parseInt(mins.value, 10) || 0, ph: ph.value.trim() || "0" };
    };
    byId("r-steps").appendChild(wrap);
  }
  byId("r-addline").addEventListener("click", function () {
    if (!state.chemicals.length) { fail("Add a dye or auxiliary under Dyes & auxiliaries first."); return; }
    lineRow(null);
  });
  byId("r-addstep").addEventListener("click", function () { stepRow(null); });

  function resetRecipeForm() {
    editingCode = null;
    byId("r-form").reset();
    byId("r-form-title").textContent = "Add a recipe";
    byId("r-code").readOnly = false;
    clear(byId("r-lines")); clear(byId("r-steps"));
  }
  byId("r-reset").addEventListener("click", resetRecipeForm);

  function editRecipe(r) {
    resetRecipeForm();
    editingCode = r.code;
    byId("r-form-title").textContent = "Edit " + r.code + " (saving makes version " + (r.version + 1) + ")";
    byId("r-code").value = r.code; byId("r-code").readOnly = true;
    byId("r-name").value = r.name; byId("r-buyer").value = r.buyer; byId("r-card").value = r.shadeCard;
    byId("r-sub").value = r.substrate; byId("r-class").value = r.dyeClass;
    byId("r-l").value = r.lab ? r.lab.l : ""; byId("r-a").value = r.lab ? r.lab.a : ""; byId("r-b").value = r.lab ? r.lab.b : "";
    byId("r-usehex").checked = !!r.hex; if (r.hex) byId("r-hex").value = r.hex;
    byId("r-lr").value = r.liquorRatio; byId("r-tol").value = r.tolerance === "0" ? "" : r.tolerance;
    byId("r-notes").value = r.notes;
    r.lines.forEach(lineRow);
    r.steps.forEach(stepRow);
    showTab("recipes");
    byId("r-form-title").scrollIntoView();
  }

  function readRows(id) {
    return Array.prototype.map.call(byId(id).children, function (w) { return w.read(); });
  }
  function saveRecipe(recipe) {
    return api("PUT", "/api/recipe", recipe).then(function (saved) {
      flash("Saved " + saved.code + " version " + saved.version + ".", "ok");
      return load();
    });
  }
  byId("r-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var recipe;
    try {
      recipe = {
        code: byId("r-code").value.trim(), name: byId("r-name").value.trim(), buyer: byId("r-buyer").value.trim(),
        shadeCard: byId("r-card").value.trim(), substrate: byId("r-sub").value.trim(), dyeClass: byId("r-class").value.trim(),
        lab: labFrom(byId("r-l").value, byId("r-a").value, byId("r-b").value),
        hex: byId("r-usehex").checked ? byId("r-hex").value : "",
        liquorRatio: byId("r-lr").value.trim(), tolerance: byId("r-tol").value.trim() || "0",
        lines: readRows("r-lines"), steps: readRows("r-steps"), notes: byId("r-notes").value.trim()
      };
    } catch (e) { fail(e); return; }
    saveRecipe(recipe).then(resetRecipeForm).catch(fail);
  });
  function deleteRecipe(code) {
    if (!window.confirm("Delete recipe " + code + "? Lots already dyed keep their own copy.")) return;
    api("DELETE", "/api/recipe" + query({ code: code })).then(function () { flash("Deleted " + code + ".", "ok"); load(); }).catch(fail);
  }

  /* ---------- batch card ---------- */

  function renderRecipeSelect() {
    var sel = byId("c-recipe"), keep = sel.value;
    clear(sel);
    state.recipes.forEach(function (r) { option(sel, r.code, r.code + " — " + r.name, r.code === keep); });
    if (!byId("c-date").value) byId("c-date").value = state.today;
  }
  function pickRecipe(code) {
    showTab("card");
    byId("c-recipe").value = code;
    byId("c-kg").focus();
  }

  function renderCard(box, card, meta) {
    clear(box);
    var recipe = meta.recipe || {};
    var h = el("div", "cardhead");
    var live = cardRecipe(card.recipeCode);
    h.appendChild(swatch(meta.swatch || recipe.swatch || recipe.hex || (live && live.swatch) || null, true));
    var t = el("div");
    t.appendChild(el("h3", null, (meta.lot ? meta.lot + " · " : "") + card.recipeCode + " v" + card.recipeVersion + " — " + (recipe.name || "")));
    t.appendChild(el("div", "meta", [card.fabricKg + " kg goods", "liquor 1:" + card.liquorRatio + " = " + card.liquor + " L",
      meta.date, meta.machine, meta.order].filter(Boolean).join(" · ")));
    h.appendChild(t);
    box.appendChild(h);

    var table = el("table", "breakdown");
    var body = head(table, ["Chemical", "#Dose", "#Weigh out", "#Cost", "#" + card.taxLabel]);
    card.lines.forEach(function (l) {
      body.appendChild(row([{ nodes: [document.createTextNode(l.name), el("span", "sub2", l.kind)] },
        { text: l.amount + " " + unitLabel(l.unit), cls: "num" }, { text: l.weigh, cls: "num" },
        { text: money(l.cost), cls: "num" }, { text: l.tax + " @ " + l.taxRate + "%", cls: "num" }]));
    });
    body.appendChild(row(["Chemicals before tax", "", "", { text: money(card.subtotal), cls: "num" }, ""], "sub"));
    body.appendChild(row([card.taxLabel, "", "", { text: money(card.tax), cls: "num" }, ""], "sub"));
    body.appendChild(row(["Total", "", "per kg goods " + money(card.perKg), { text: money(card.total), cls: "num" }, ""], "total"));
    box.appendChild(table);

    if (card.steps.length) {
      var st = el("table", "breakdown");
      var sb = head(st, ["Step", "#Temperature", "#Time", "#pH"]);
      card.steps.forEach(function (s, i) {
        sb.appendChild(row([(i + 1) + ". " + s.name, { text: s.tempC + " °C", cls: "num" }, { text: s.minutes + " min", cls: "num" },
          { text: s.ph === "0" ? "—" : s.ph, cls: "num" }]));
      });
      box.appendChild(el("h3", "sub", "Process"));
      box.appendChild(st);
    }
    if (card.findings.length) {
      var ul = el("ul", "findings");
      card.findings.forEach(function (f) { ul.appendChild(el("li", f.severity, f.message)); });
      box.appendChild(ul);
    }
  }

  function cardRecipe(code) {
    return state.recipes.filter(function (r) { return r.code === code; })[0];
  }
  byId("c-preview").addEventListener("click", function () {
    var code = byId("c-recipe").value;
    api("GET", "/api/card" + query({ recipe: code, kg: byId("c-kg").value.trim() })).then(function (card) {
      flash("Preview only. Issue the lot to number it and enter it in the log.");
      renderCard(byId("c-out"), card, { recipe: cardRecipe(code), date: byId("c-date").value });
    }).catch(fail);
  });
  byId("c-issue").addEventListener("click", function () {
    var req = { recipe: byId("c-recipe").value, fabricKg: byId("c-kg").value.trim(), date: byId("c-date").value,
      lot: byId("c-lot").value.trim(), machine: byId("c-machine").value.trim(), order: byId("c-order").value.trim() };
    api("POST", "/api/batch", req).then(function (b) {
      flash("Issued " + b.lot + ". Record what was really weighed and run under Lot log.", "ok");
      renderCard(byId("c-out"), b.card, { recipe: b.recipe, lot: b.lot, date: b.date, machine: b.machine, order: b.order });
      byId("c-lot").value = "";
      load();
    }).catch(fail);
  });
  byId("c-print").addEventListener("click", function () { window.print(); });

  /* ---------- lot log ---------- */

  function renderLots() {
    var body = head(byId("l-table"), ["", "Lot", "Date", "Recipe", "#Goods", "Machine / order", "Status", ""]);
    if (!state.batches.length) {
      body.appendChild(row([{ text: "No lots yet. Issue one from Batch card.", cls: "empty" }]));
      return;
    }
    state.batches.forEach(function (b) {
      body.appendChild(row([
        { node: swatch(b.resultHex || b.recipe.hex || null) },
        { text: b.lot, cls: "mono" }, b.date,
        { nodes: [document.createTextNode(b.recipe.code + " v" + b.recipe.version), el("span", "sub2", b.recipe.name)] },
        { text: b.card.fabricKg + " kg", cls: "num" },
        [b.machine, b.order].filter(Boolean).join(" · "),
        { node: statusChip(b.status) },
        { nodes: [button("Open", function () { openLot(b.lot); }), button("Delete", function () { deleteLot(b.lot); }, "danger")] }
      ]));
    });
  }
  function deleteLot(lot) {
    if (!window.confirm("Delete lot " + lot + " from the log?")) return;
    api("DELETE", "/api/batch" + query({ lot: lot })).then(function () { flash("Deleted " + lot + ".", "ok"); clear(byId("l-detail")); load(); }).catch(fail);
  }

  function openLot(lot) {
    var b = state.batches.filter(function (x) { return x.lot === lot; })[0];
    if (!b) return;
    var box = byId("l-detail");
    clear(box);
    var wrap = el("div", "detail");
    box.appendChild(wrap);
    var cardBox = el("div");
    renderCard(cardBox, b.card, { recipe: b.recipe, swatch: b.resultHex, lot: b.lot, date: b.date, machine: b.machine, order: b.order });
    wrap.appendChild(cardBox);

    wrap.appendChild(el("h3", "sub", "What actually happened"));
    wrap.appendChild(el("p", "hint", "Type what was really weighed, in grams. Leave a line blank if it was not checked. Shading additions after the first drop go below; any addition means the lot was not right first time."));
    var weighed = {};
    b.weighed.forEach(function (w) { weighed[w.chemical] = w.mg; });
    var wInputs = [];
    var wt = el("table", "breakdown");
    var wb = head(wt, ["Chemical", "#Target", "Weighed, g"]);
    b.card.lines.forEach(function (l) {
      var i = input(weighed[l.chemical] !== undefined ? mgToGrams(weighed[l.chemical]) : "", "grams", "decimal");
      i.setAttribute("aria-label", "Weighed grams of " + l.name);
      wInputs.push({ chemical: l.chemical, input: i });
      wb.appendChild(row([l.name, { text: l.weigh, cls: "num" }, { node: i }]));
    });
    wrap.appendChild(wt);

    var litres = input(b.liquorMl ? mlToLitres(b.liquorMl) : "", "litres", "decimal");
    wrap.appendChild(labelled("Bath volume, litres (card: " + b.card.liquor + " L)", litres));

    var sInputs = [];
    if (b.card.steps.length) {
      var stt = el("table", "breakdown");
      var stb = head(stt, ["Step", "#Target", "Actual °C", "Actual min"]);
      b.card.steps.forEach(function (s, i) {
        var a = b.steps[i] || {};
        var t = input(a.tempC !== undefined ? a.tempC : "", "°C", "numeric");
        var m = input(a.minutes !== undefined ? a.minutes : "", "min", "numeric");
        sInputs.push({ name: s.name, t: t, m: m });
        stb.appendChild(row([s.name, { text: s.tempC + " °C / " + s.minutes + " min", cls: "num" }, { node: t }, { node: m }]));
      });
      wrap.appendChild(stt);
    }

    wrap.appendChild(el("h3", "sub", "Shading additions"));
    var adds = el("div");
    wrap.appendChild(adds);
    function addRow(a) {
      var r = el("div", "rowedit adds");
      var sel = el("select");
      state.chemicals.forEach(function (c) { option(sel, c.id, c.name, a && a.chemical === c.id); });
      var g = input(a ? mgToGrams(a.mg) : "", "grams", "decimal");
      r.appendChild(sel); r.appendChild(g);
      r.appendChild(button("Remove", function () { r.remove(); }, "danger"));
      r.read = function () { return { chemical: sel.value, grams: g.value.trim() }; };
      adds.appendChild(r);
    }
    b.additions.forEach(addRow);
    var ab = el("div", "btnrow");
    ab.appendChild(button("Add an addition", function () { addRow(null); }, "btn ghost"));
    wrap.appendChild(ab);

    wrap.appendChild(el("h3", "sub", "Result"));
    var r3 = el("div", "row3");
    var rl = input(b.resultLab ? b.resultLab.l : "", "L*", "decimal"),
      ra = input(b.resultLab ? b.resultLab.a : "", "a*", "decimal"),
      rb = input(b.resultLab ? b.resultLab.b : "", "b*", "decimal");
    function labelled(text, node) {
      var f = el("div", "field");
      var id = "l-f-" + text.replace(/[^a-z]/gi, "").toLowerCase();
      var lb = el("label", null, text);
      lb.htmlFor = id;
      if (node.tagName === "INPUT" || node.tagName === "SELECT") node.id = id;
      f.appendChild(lb); f.appendChild(node);
      return f;
    }
    [["Result L*", rl], ["a*", ra], ["b*", rb]].forEach(function (p) { r3.appendChild(labelled(p[0], p[1])); });
    wrap.appendChild(r3);
    var r3b = el("div", "row3");
    var pick = el("div", "pickrow");
    var hex = el("input"); hex.type = "color"; hex.value = b.resultHex || "#808080";
    var useHex = el("input"); useHex.type = "checkbox"; useHex.checked = !!b.resultHex && !b.resultLab;
    hex.addEventListener("input", function () { useHex.checked = true; });
    var lab = el("label", "inline"); lab.appendChild(useHex); lab.appendChild(document.createTextNode(" screen colour (approximate)"));
    pick.appendChild(hex); pick.appendChild(lab);
    var status = el("select");
    ["planned", "dyed", "approved", "rejected"].forEach(function (s) { option(status, s, s, b.status === s); });
    var notes = input(b.notes, "notes");
    hex.setAttribute("aria-label", "Result screen colour");
    r3b.appendChild(labelled("or a screen colour", pick));
    r3b.appendChild(labelled("Status", status));
    r3b.appendChild(labelled("Notes", notes));
    wrap.appendChild(r3b);

    var reportBox = el("div");
    var btns = el("div", "btnrow");
    btns.appendChild(button("Save and compare", function () {
      var req;
      try {
        var resultLab = labFrom(rl.value, ra.value, rb.value);
        req = {
          lot: b.lot, status: status.value, notes: notes.value,
          weighed: wInputs.map(function (w) { return { chemical: w.chemical, grams: w.input.value.trim() }; }),
          litres: litres.value.trim(),
          steps: sInputs.filter(function (s) { return s.t.value.trim() !== "" || s.m.value.trim() !== ""; }).length
            ? sInputs.map(function (s) { return { name: s.name, tempC: parseInt(s.t.value, 10) || 0, minutes: parseInt(s.m.value, 10) || 0, ph: "0" }; })
            : [],
          additions: Array.prototype.map.call(adds.children, function (r) { return r.read(); }),
          resultLab: resultLab,
          resultHex: !resultLab && useHex.checked ? hex.value : ""
        };
      } catch (e) { fail(e); return; }
      api("PUT", "/api/batch", req).then(function (rep) {
        flash("Saved " + b.lot + ".", "ok");
        renderReport(reportBox, rep, b);
        return api("GET", "/api/state").then(function (s) { state = s; renderLots(); renderRecipes(); });
      }).catch(fail);
    }, "btn primary"));
    btns.appendChild(button("Show comparison", function () {
      api("GET", "/api/report" + query({ lot: b.lot })).then(function (rep) { renderReport(reportBox, rep, b); }).catch(fail);
    }, "btn ghost"));
    wrap.appendChild(btns);
    wrap.appendChild(reportBox);
    wrap.scrollIntoView();
  }

  function mgToGrams(mg) {
    var s = String(Math.abs(mg)).padStart(4, "0");
    var g = s.slice(0, -3) + "." + s.slice(-3);
    return (mg < 0 ? "-" : "") + g.replace(/\.?0+$/, "");
  }
  function mlToLitres(ml) { return mgToGrams(ml); }

  function renderReport(box, rep, batch) {
    clear(box);
    box.appendChild(el("h3", "sub", "Actual against target — " + rep.lot));
    var shade = rep.shade === "pass" ? chip("shade pass", "green") : rep.shade === "fail" ? chip("shade fail", "red") : chip("shade not measured");
    var line = el("p");
    line.appendChild(shade);
    if (rep.deltaE !== null) line.appendChild(document.createTextNode("  ΔE00 " + (rep.approximate ? "≈ " : "") + rep.deltaE.toFixed(2) + " (limit " + rep.tolerance + "; ΔE76 " + rep.deltaE76.toFixed(2) + ")  "));
    line.appendChild(rep.rightFirstTime ? chip("right first time", "green") : chip("not right first time", rep.status === "approved" || rep.status === "rejected" ? "amber" : ""));
    box.appendChild(line);

    var t = el("table", "breakdown");
    var body = head(t, ["Chemical", "#Target", "#Weighed", "#Difference", "#%"]);
    rep.lines.forEach(function (l) {
      body.appendChild(row([l.name, { text: l.target, cls: "num" }, { text: l.recorded ? l.actual : "—", cls: "num" },
        { text: l.recorded ? mgToGrams(l.diffMg) + " g" : "", cls: "num" }, { text: l.recorded ? l.diffPct + " %" : "", cls: "num" }],
        l.within ? "" : "bad"));
    });
    if (rep.liquorActual) {
      body.appendChild(row(["Bath, litres", { text: rep.liquorTarget, cls: "num" }, { text: rep.liquorActual, cls: "num" }, "",
        { text: rep.liquorDiffPct + " %", cls: "num" }], rep.liquorOk ? "" : "bad"));
    }
    box.appendChild(t);

    if (rep.additions.length) {
      var at = el("table", "breakdown");
      var ab = head(at, ["Addition", "#Weight", "#Of original dose"]);
      rep.additions.forEach(function (a) {
        ab.appendChild(row([a.name, { text: a.weigh, cls: "num" }, { text: a.ofTarget === "0" ? "new" : a.ofTarget + " %", cls: "num" }]));
      });
      box.appendChild(at);
    }
    if (rep.flags.length) {
      var ul = el("ul", "findings");
      rep.flags.forEach(function (f) { ul.appendChild(el("li", "warn", f)); });
      box.appendChild(ul);
    } else {
      box.appendChild(el("p", "empty", "Nothing outside tolerance."));
    }

    box.appendChild(el("h3", "sub", "What this lot actually received"));
    box.appendChild(el("p", "hint", "Weighed amounts plus additions, turned back into the recipe's own units. If this lot was approved after additions, this is a better starting point for the next lot than the recipe it was issued from."));
    var ct = el("table", "breakdown");
    var cb = head(ct, ["Chemical", "#Issued at", "#Received"]);
    rep.achieved.forEach(function (a) {
      var orig = batch.recipe.lines.filter(function (l) { return l.chemical === a.chemical; })[0];
      var c = state.chemicals.filter(function (x) { return x.id === a.chemical; })[0];
      cb.appendChild(row([c ? c.name : a.chemical, { text: orig ? orig.amount + " " + unitLabel(orig.unit) : "—", cls: "num" },
        { text: a.amount + " " + unitLabel(a.unit), cls: "num" }]));
    });
    box.appendChild(ct);
    var current = cardRecipe(batch.recipe.code);
    if (current && rep.status === "approved") {
      var br = el("div", "btnrow");
      br.appendChild(button("Save as the next version of " + current.code, function () {
        if (!window.confirm("Replace the doses of " + current.code + " with what lot " + rep.lot + " received?")) return;
        saveRecipe({
          code: current.code, name: current.name, buyer: current.buyer, shadeCard: current.shadeCard, substrate: current.substrate,
          dyeClass: current.dyeClass, lab: current.lab, hex: current.hex, liquorRatio: current.liquorRatio,
          lines: rep.achieved, steps: current.steps, tolerance: current.tolerance,
          notes: (current.notes ? current.notes + " · " : "") + "doses from lot " + rep.lot
        }).catch(fail);
      }, "btn ghost"));
      box.appendChild(br);
    }
  }

  /* ---------- chemicals ---------- */

  function renderChemicals() {
    var body = head(byId("ch-table"), ["Code", "Name", "Kind", "#Price / kg", "#Tax %", "CAS", "ZDHC", ""]);
    if (!state.chemicals.length) {
      body.appendChild(row([{ text: "No dyes or auxiliaries yet. Add them below with the price you pay.", cls: "empty" }]));
    }
    state.chemicals.forEach(function (c) {
      body.appendChild(row([{ text: c.id, cls: "mono" }, { nodes: [document.createTextNode(c.name), el("span", "sub2", [c.ciName, c.supplier].filter(Boolean).join(" · "))] },
        c.kind, { text: money(c.pricePerKg), cls: "num" }, { text: c.taxRate, cls: "num" }, { text: c.cas.join(", "), cls: "mono" },
        c.zdhcLevel ? "Level " + c.zdhcLevel : "—",
        { nodes: [button("Edit", function () { editChemical(c); }), button("Delete", function () { deleteChemical(c.id); }, "danger")] }]));
    });
    if (!byId("ch-tax").value) byId("ch-tax").value = state.settings.defaultTaxRate;
  }
  function editChemical(c) {
    byId("ch-id").value = c.id; byId("ch-name").value = c.name; byId("ch-kind").value = c.kind;
    byId("ch-ci").value = c.ciName; byId("ch-supplier").value = c.supplier; byId("ch-hsn").value = c.hsn;
    byId("ch-price").value = c.pricePerKg; byId("ch-tax").value = c.taxRate; byId("ch-zdhc").value = String(c.zdhcLevel);
    byId("ch-cas").value = c.cas.join(", "); byId("ch-notes").value = c.notes;
    byId("ch-id").focus();
  }
  byId("ch-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var c = {
      id: byId("ch-id").value.trim(), name: byId("ch-name").value.trim(), kind: byId("ch-kind").value,
      ciName: byId("ch-ci").value.trim(), supplier: byId("ch-supplier").value.trim(), hsn: byId("ch-hsn").value.trim(),
      pricePerKg: byId("ch-price").value.trim() || "0", taxRate: byId("ch-tax").value.trim() || "0",
      zdhcLevel: parseInt(byId("ch-zdhc").value, 10), notes: byId("ch-notes").value.trim(),
      cas: byId("ch-cas").value.split(",").map(function (s) { return s.trim(); }).filter(Boolean)
    };
    api("PUT", "/api/chemical", c).then(function (saved) {
      flash("Saved " + saved.name + ".", "ok");
      byId("ch-form").reset();
      byId("ch-tax").value = state.settings.defaultTaxRate;
      load();
    }).catch(fail);
  });
  function deleteChemical(id) {
    if (!window.confirm("Delete " + id + "?")) return;
    api("DELETE", "/api/chemical" + query({ id: id })).then(function () { flash("Deleted " + id + ".", "ok"); load(); }).catch(fail);
  }

  /* ---------- settings ---------- */

  function fillSettings() {
    var s = state.settings;
    byId("st-business").value = s.business; byId("st-currency").value = s.currency; byId("st-taxlabel").value = s.taxLabel;
    byId("st-prefix").value = s.lotPrefix; byId("st-tax").value = s.defaultTaxRate; byId("st-shade").value = s.shadeTolerance;
    byId("st-weigh").value = s.weighTolerance; byId("st-liquor").value = s.liquorTolerance;
    byId("st-temp").value = s.tempTolerance; byId("st-time").value = s.timeTolerance; byId("st-zdhc").value = String(s.minZdhcLevel);
    byId("st-restricted").value = s.restricted.map(function (r) { return [r.cas, r.name, r.source, r.note].join(" | "); }).join("\n");
  }
  byId("st-save").addEventListener("click", function () {
    var restricted = byId("st-restricted").value.split("\n").map(function (line) { return line.trim(); }).filter(Boolean).map(function (line) {
      var p = line.split("|").map(function (x) { return x.trim(); });
      return { cas: p[0] || "", name: p[1] || "", source: p[2] || "", note: p.slice(3).join(" | ") };
    });
    var s = {
      business: byId("st-business").value.trim(), currency: byId("st-currency").value, taxLabel: byId("st-taxlabel").value,
      lotPrefix: byId("st-prefix").value.trim(), defaultTaxRate: byId("st-tax").value.trim() || "0",
      shadeTolerance: byId("st-shade").value.trim(), weighTolerance: byId("st-weigh").value.trim() || "0",
      liquorTolerance: byId("st-liquor").value.trim() || "0", tempTolerance: parseInt(byId("st-temp").value, 10) || 0,
      timeTolerance: parseInt(byId("st-time").value, 10) || 0, minZdhcLevel: parseInt(byId("st-zdhc").value, 10), restricted: restricted
    };
    api("PUT", "/api/settings", s).then(function () { flash("Settings saved.", "ok"); load(); }).catch(fail);
  });

  load();
})();
