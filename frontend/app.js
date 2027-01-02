const api = {
  async req(path, options = {}) {
    const res = await fetch(path, {
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", ...(options.headers || {}) },
      ...options,
    });
    const text = await res.text();
    const data = text ? JSON.parse(text) : {};
    if (!res.ok) throw new Error(data.error || "Request failed");
    return data;
  },
  session: () => api.req("/api/session"),
  login: (password) => api.req("/api/login", { method: "POST", body: JSON.stringify({ password }) }),
  logout: () => api.req("/api/logout", { method: "POST", body: "{}" }),
  rentals: () => api.req("/api/rentals"),
  matrix: () => api.req("/api/rentals/matrix"),
  rental: (id) => api.req(`/api/rentals/${id}`),
  create: (url, pastedText) => api.req("/api/rentals", { method: "POST", body: JSON.stringify({ url, pastedText }) }),
  paste: (id, pastedText) => api.req(`/api/rentals/${id}/paste`, { method: "POST", body: JSON.stringify({ pastedText }) }),
  patchRental: (id, body) => api.req(`/api/rentals/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteRental: (id) => api.req(`/api/rentals/${id}`, { method: "DELETE" }),
  patchChecklist: (id, items) => api.req(`/api/rentals/${id}/checklist`, { method: "PATCH", body: JSON.stringify({ items }) }),
  patchMetrics: (id, metrics) => api.req(`/api/rentals/${id}/metrics`, { method: "PATCH", body: JSON.stringify({ metrics }) }),
  saveDossier: (id, body) => api.req(`/api/rentals/${id}/dossier`, { method: "PATCH", body: JSON.stringify(body) }),
  saveFloorPlan: (id, body) => api.req(`/api/rentals/${id}/floorplan`, { method: "PATCH", body: JSON.stringify(body) }),
  async uploadFloorPlan(id, file) {
    const body = new FormData();
    body.append("image", file);
    const res = await fetch(`/api/rentals/${id}/floorplan-image`, {
      method: "POST",
      credentials: "same-origin",
      body,
    });
    const text = await res.text();
    const data = text ? JSON.parse(text) : {};
    if (!res.ok) throw new Error(data.error || "Request failed");
    return data;
  },
  deleteFloorPlanImage: (id) => api.req(`/api/rentals/${id}/floorplan-image`, { method: "DELETE" }),
  furniture: () => api.req("/api/furniture"),
  createFurniture: (body) => api.req("/api/furniture", { method: "POST", body: JSON.stringify(body) }),
  deleteFurniture: (id) => api.req(`/api/furniture/${id}`, { method: "DELETE" }),
  processOne: (id) => api.req(`/api/rentals/${id}/process`, { method: "POST", body: "{}" }),
  processAll: () => api.req("/api/rentals/process", { method: "POST", body: "{}" }),
  chatState: () => api.req("/api/chat"),
};

function money(v) {
  return v == null ? "Rent unknown" : `$${Number(v).toLocaleString("en-AU")}/week`;
}

function stamp(score, provisional) {
  const value = score == null ? "—" : Math.round(score);
  return `<div class="stamp"><div><strong>${value}</strong><small>${score == null ? "OPEN" : provisional ? "PROV" : "SCORE"}</small></div></div>`;
}

function studyLabel(rental) {
  if (rental.hasStudy === true) return "study";
  if (rental.hasStudy === false) return "no study";
  return "study unknown";
}

const INSPECTION_STATUS_LABELS = {
  all: "All",
  no: "No",
  contacted: "Contacted",
  booked: "Booked",
  complete: "Complete",
};

function inspectionStatus(rental) {
  const value = String(rental?.inspectionStatus || "no").toLowerCase();
  if (value === "contacted" || value === "booked" || value === "complete") return value;
  return "no";
}

function chips(rental) {
  const bits = [];
  const status = inspectionStatus(rental);
  if (status === "contacted") bits.push(`<span class="chip contacted">Agent contacted</span>`);
  if (status === "booked") bits.push(`<span class="chip booked">Inspection booked</span>`);
  if (status === "complete") bits.push(`<span class="chip complete">Inspection complete</span>`);
  if (rental.unmetCount) bits.push(`<span class="chip unmet">${rental.unmetCount} unmet</span>`);
  if (rental.missingCount) bits.push(`<span class="chip missing">${rental.missingCount} missing</span>`);
  if (rental.score != null) bits.push(`<span class="chip pass">${Math.round(rental.score)} / 100</span>`);
  if (rental.rank != null) bits.push(`<span class="chip rank">Rank ${rental.rank}</span>`);
  return bits.join("");
}

function rankedCount(rentals) {
  return (rentals || []).filter((rental) => rental.rank != null).length;
}

function rentalMatchesBoard(rental, query, statusFilter) {
  if (!rentalMatchesSearch(rental, query)) return false;
  if (!statusFilter || statusFilter === "all") return true;
  return inspectionStatus(rental) === statusFilter;
}

function rankLimit(rental, rentals) {
  const ranked = rankedCount(rentals);
  return rental?.rank == null ? ranked + 1 : Math.max(ranked, 1);
}

function rankLabel(rental) {
  return rental?.rank == null ? "Unranked" : `Rank ${rental.rank}`;
}

function rankControlHTML(rental, rentals, disabled = false) {
  const max = rankLimit(rental, rentals);
  const options = [`<option value=""${rental?.rank == null ? " selected" : ""}>Unranked</option>`];
  for (let n = 1; n <= max; n++) {
    options.push(`<option value="${n}"${rental?.rank === n ? " selected" : ""}>Rank ${n}</option>`);
  }
  return `<label class="rank-control" data-rank-control="${escapeHTML(rental.id)}">
    <span>Household rank</span>
    <select data-rank="${escapeHTML(rental.id)}" aria-label="Household rank for ${escapeHTML(rental.address || rental.listingTitle || "listing")}" ${disabled ? "disabled" : ""}>${options.join("")}</select>
  </label>`;
}

function listingPhoto(rental, className) {
  if (!rental?.imageUrl) return "";
  return `<img class="${className} listing-photo" src="${escapeHTML(rental.imageUrl)}" alt="${escapeHTML(rental.address || rental.listingTitle || "Listing photo")}" referrerpolicy="no-referrer" />`;
}

function inspectionTimesLabel(rental) {
  const times = rental?.inspectionTimes || [];
  return times.length ? times.join(" · ") : "None listed";
}

function inspectionTimesHTML(rental) {
  const times = rental?.inspectionTimes || [];
  if (!times.length) return "";
  return `<ul class="inspection-times">${times.map((item) => `<li>${escapeHTML(item)}</li>`).join("")}</ul>`;
}

function sectionSlug(name) {
  return String(name).toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "section";
}

function flagsSummary(unmet, missing) {
  return `${unmet.length} unmet · ${missing.length} missing`;
}

function metricsSummary(metrics) {
  const list = metrics || [];
  const filled = list.filter((m) => String(m.value || "").trim()).length;
  return `${filled} of ${list.length} filled`;
}

function notesSummary(rental) {
  const bits = [];
  const status = inspectionStatus(rental);
  if (status === "contacted") bits.push("contacted");
  if (status === "booked") bits.push("booked");
  if (status === "complete") bits.push("complete");
  if (rental.inspectionDate) bits.push("dated");
  if (String(rental.notes || "").trim()) bits.push("has notes");
  return bits.join(" · ") || "Empty";
}

function checklistSummary(items) {
  const unknown = items.filter((item) => item.status !== "PASS" && item.status !== "FAIL").length;
  const fail = items.filter((item) => item.status === "FAIL").length;
  const bits = [unknown ? `${unknown} unknown` : "All checked"];
  if (fail) bits.push(`${fail} fail`);
  return bits.join(" · ");
}

const DOSSIER_PHASES = [
  { label: "Pre-viewing", sections: ["Pre-viewing"] },
  { label: "During viewing", sections: ["Space and layout", "Light and outdoor space", "Property condition", "Building and practicalities"] },
  { label: "Online research", sections: ["Online research"] },
];

function metricsForSection(metrics, section) {
  return (metrics || []).filter((metric) => metric.section === section);
}

function sectionInputSummary(items, metrics) {
  const bits = [];
  if ((metrics || []).length) bits.push(metricsSummary(metrics));
  if ((items || []).length) bits.push(checklistSummary(items));
  return bits.join(" · ") || "Empty";
}

function rentalTitle(rental) {
  return rental?.address || rental?.listingTitle || "Untitled listing";
}

function processStatusLabel(item) {
  if (item.status === "running") return "Scoring";
  if (item.status === "done") return item.score == null ? "Done" : `Done · ${Math.round(item.score)}`;
  if (item.status === "failed") return "Failed";
  return "Waiting";
}

function rentalSearchText(rental) {
  return [
    rental?.address,
    rental?.suburb,
    rental?.listingTitle,
    rental?.url,
    rental?.source,
    rental?.notes,
    rental?.listingDescription,
    rental?.recommendation,
  ].map((value) => String(value || "")).join(" ");
}

function wildcardPattern(query) {
  const trimmed = String(query || "").trim();
  if (!trimmed) return "";
  const escaped = trimmed.replace(/[.+?^${}()|[\]\\]/g, "\\$&");
  const body = escaped.replace(/\*/g, ".*");
  return trimmed.includes("*") ? `.*${body}.*` : `.*${escaped}.*`;
}

function rentalMatchesSearch(rental, query) {
  const pattern = wildcardPattern(query);
  if (!pattern) return true;
  return new RegExp(pattern, "i").test(rentalSearchText(rental));
}

function inspectionDateInputType(value) {
  const text = String(value || "");
  if (!text || /^\d{4}-\d{2}-\d{2}$/.test(text)) return "date";
  if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/.test(text)) return "datetime-local";
  return "text";
}

function emptyFloorPlanLayout() {
  return { calibration: null, placements: [] };
}

function cloneFloorPlanLayout(layout) {
  const src = layout || emptyFloorPlanLayout();
  return {
    calibration: src.calibration ? { ...src.calibration } : null,
    placements: (src.placements || []).map((item) => ({ ...item })),
  };
}

function floorPlanLayoutsEqual(a, b) {
  return JSON.stringify(cloneFloorPlanLayout(a)) === JSON.stringify(cloneFloorPlanLayout(b));
}

function storedFloorPlanSrc(rental) {
  if (!rental?.id || !rental.floorPlanStored) return "";
  return `/api/rentals/${encodeURIComponent(rental.id)}/floorplan-image?v=${encodeURIComponent(rental.updatedAt || "1")}`;
}

function floorPlanDisplaySrc(saved, inputUrl) {
  const typed = (inputUrl || "").trim();
  if (typed) return typed;
  return storedFloorPlanSrc(saved) || saved?.floorPlanUrl || "";
}

function floorPlanSummary(rental, layout) {
  if (!rental?.floorPlanUrl && !rental?.floorPlanStored) return "No plan stored";
  const placements = layout?.placements || rental?.floorPlanLayout?.placements || [];
  const scaled = (layout?.calibration || rental?.floorPlanLayout?.calibration) ? "scaled" : "scale needed";
  return `${placements.length} piece${placements.length === 1 ? "" : "s"} · ${scaled}`;
}

function furnitureById(items, id) {
  return (items || []).find((item) => item.id === id) || null;
}

const FLOOR_PLAN_MIN_ZOOM = 1;
const FLOOR_PLAN_MAX_ZOOM = 6;
const FLOOR_PLAN_MIN_LINE = 0.008;

function emptyFloorPlanView() {
  return { zoom: 1, panX: 0, panY: 0, fullscreen: false };
}

function cloneFloorPlanView(view) {
  const src = view || emptyFloorPlanView();
  return {
    zoom: clampFloorPlanZoom(Number(src.zoom) || 1),
    panX: Number(src.panX) || 0,
    panY: Number(src.panY) || 0,
    fullscreen: !!src.fullscreen,
  };
}

function clampFloorPlanZoom(zoom) {
  return Math.max(FLOOR_PLAN_MIN_ZOOM, Math.min(FLOOR_PLAN_MAX_ZOOM, zoom));
}

function clampUnit(value) {
  return Math.max(0, Math.min(1, value));
}

function calibrationAxisForPoints(a, b) {
  return Math.abs((b?.x || 0) - (a?.x || 0)) >= Math.abs((b?.y || 0) - (a?.y || 0)) ? "h" : "v";
}

function snapDrawnCalibration(start, current) {
  const axis = calibrationAxisForPoints(start, current);
  if (axis === "h") {
    return {
      axis,
      points: [
        { x: clampUnit(start.x), y: clampUnit(start.y) },
        { x: clampUnit(current.x), y: clampUnit(start.y) },
      ],
    };
  }
  return {
    axis,
    points: [
      { x: clampUnit(start.x), y: clampUnit(start.y) },
      { x: clampUnit(start.x), y: clampUnit(current.y) },
    ],
  };
}

function snapExistingCalibration(cal) {
  const a = { x: cal.x1, y: cal.y1 };
  const b = { x: cal.x2, y: cal.y2 };
  const axis = calibrationAxisForPoints(a, b);
  if (axis === "h") {
    const y = clampUnit((a.y + b.y) / 2);
    return { axis, points: [{ x: clampUnit(a.x), y }, { x: clampUnit(b.x), y }] };
  }
  const x = clampUnit((a.x + b.x) / 2);
  return { axis, points: [{ x, y: clampUnit(a.y) }, { x, y: clampUnit(b.y) }] };
}

function calibrationLineLength(points) {
  if (!points || points.length !== 2) return 0;
  return Math.hypot(points[1].x - points[0].x, points[1].y - points[0].y);
}

function calibrationLineMarkup(points, calibrating) {
  if (!points || points.length !== 2) return "";
  const line = `<line x1="${points[0].x * 100}%" y1="${points[0].y * 100}%" x2="${points[1].x * 100}%" y2="${points[1].y * 100}%"></line>`;
  if (!calibrating) return line;
  return `${line}<line class="floor-plan-scale-hit" x1="${points[0].x * 100}%" y1="${points[0].y * 100}%" x2="${points[1].x * 100}%" y2="${points[1].y * 100}%"></line>`;
}

function calibrationHandlesMarkup(points, calibrating) {
  if (!calibrating || !points || points.length !== 2) return "";
  return points.map((point, index) => `<button type="button" class="floor-plan-handle" data-handle="${index}" style="left:${point.x * 100}%;top:${point.y * 100}%;" aria-label="Scale handle ${index + 1}"></button>`).join("");
}

function visibleCalibrationPoints(layout, draft, calibrating) {
  if (calibrating && (draft?.calibrationPoints || []).length === 2) return draft.calibrationPoints;
  const cal = layout?.calibration;
  if (!cal) return [];
  return [{ x: cal.x1, y: cal.y1 }, { x: cal.x2, y: cal.y2 }];
}

function cloneDossierDraft(detail) {
  if (!detail?.rental) return null;
  return {
    rentalId: detail.rental.id,
    metrics: (detail.metrics || []).map((metric) => ({ ...metric, value: metric.value || "" })),
    checklist: (detail.checklist || []).map((item) => ({ ...item })),
    notes: detail.rental.notes || "",
    inspectionDate: detail.rental.inspectionDate || "",
    inspectionStatus: inspectionStatus(detail.rental),
    floorPlanUrl: detail.rental.floorPlanUrl || "",
    floorPlanStored: !!detail.rental.floorPlanStored,
    floorPlanLayout: cloneFloorPlanLayout(detail.rental.floorPlanLayout),
    selectedPlacementId: null,
    calibrating: false,
    calibrationPoints: [],
    calibrationAxis: null,
    calibrationMetres: detail.rental.floorPlanLayout?.calibration?.metres || "",
    floorPlanView: emptyFloorPlanView(),
  };
}

function dossierDraftIsDirty(draft, detail) {
  if (!draft || !detail?.rental || draft.rentalId !== detail.rental.id) return false;
  if (draft.notes !== (detail.rental.notes || "")) return true;
  if (draft.inspectionDate !== (detail.rental.inspectionDate || "")) return true;
  if (inspectionStatus({ inspectionStatus: draft.inspectionStatus }) !== inspectionStatus(detail.rental)) return true;
  const savedMetrics = new Map((detail.metrics || []).map((metric) => [metric.key, String(metric.value || "")]));
  for (const metric of draft.metrics || []) {
    if (String(metric.value || "") !== (savedMetrics.get(metric.key) || "")) return true;
  }
  const savedChecklist = new Map((detail.checklist || []).map((item) => [item.key, item.status]));
  for (const item of draft.checklist || []) {
    if (item.status !== savedChecklist.get(item.key)) return true;
  }
  if ((draft.floorPlanUrl || "") !== (detail.rental.floorPlanUrl || "")) return true;
  if (!floorPlanLayoutsEqual(draft.floorPlanLayout, detail.rental.floorPlanLayout)) return true;
  return false;
}

const SCAN_MARKS = [
  { key: "available_timeframe", label: "Timeframe" },
  { key: "unfurnished", label: "Unfurnished" },
  { key: "bedrooms_study", label: "3 bed / 2+study" },
  { key: "two_bathrooms", label: "2 bath" },
  { key: "bathtub", label: "Bathtub" },
  { key: "air_conditioning", label: "AC" },
  { key: "master_king", label: "King bed" },
  { key: "internal_laundry", label: "Laundry" },
  { key: "outdoor_space", label: "Outdoor" },
  { key: "pool", label: "Pool" },
  { key: "washer", label: "Washer" },
  { key: "dryer", label: "Dryer" },
  { key: "dishwasher", label: "Dishwasher" },
];

function metricValue(row, key) {
  const metric = (row?.metrics || []).find((item) => item.key === key);
  return String(metric?.value || "").trim();
}

function checklistItem(row, key) {
  return (row?.checklist || []).find((item) => item.key === key) || null;
}

function layoutLabel(rental) {
  const beds = rental?.bedrooms == null ? "?" : String(rental.bedrooms).replace(/\.0$/, "");
  const study = rental?.hasStudy === true ? " + study" : rental?.hasStudy === false ? "" : "";
  const baths = rental?.bathrooms == null ? "?" : String(rental.bathrooms).replace(/\.0$/, "");
  const bathWord = Number(rental?.bathrooms) === 1 ? "bath" : "bath";
  return `${beds}${study}, ${baths} ${bathWord}`;
}

function areaLabel(row) {
  if (row?.rental?.floorArea != null) return `${row.rental.floorArea} m²`;
  const metric = metricValue(row, "floor_area");
  return metric ? `${metric} m²` : "Unknown";
}

function outdoorLabel(row) {
  const metric = metricValue(row, "outdoor_dims");
  if (metric) return metric;
  const item = checklistItem(row, "outdoor_space");
  if (item?.note) return item.note;
  if (item?.status === "PASS") return "Yes";
  if (item?.status === "FAIL") return "No";
  return "Unknown";
}

function parkingLabel(row) {
  const metric = metricValue(row, "parking_slots");
  if (metric) return metric;
  if (row?.rental?.parking == null) return "Unknown";
  const slots = Number(row.rental.parking);
  if (slots <= 0) return "None";
  if (slots < 2) return "1";
  return "2";
}

function statusMark(status, label) {
  const value = status === "PASS" || status === "FAIL" ? status : "UNKNOWN";
  const glyph = value === "PASS" ? "✓" : value === "FAIL" ? "✕" : "?";
  const title = `${label || "Checklist"}: ${value === "PASS" ? "Pass" : value === "FAIL" ? "Fail" : "Unknown"}`;
  return `<span class="mark ${value.toLowerCase()}" title="${escapeHTML(title)}">${glyph}</span>`;
}

function groupedChecklist(items) {
  const sections = [];
  const index = {};
  for (const item of items || []) {
    if (index[item.section] == null) {
      index[item.section] = sections.length;
      sections.push({ name: item.section, items: [] });
    }
    sections[index[item.section]].items.push(item);
  }
  return sections;
}

const MARK_STATUSES = ["PASS", "FAIL", "UNKNOWN"];
const MARK_STATUS_LABELS = { PASS: "Pass", FAIL: "Fail", UNKNOWN: "Unknown" };

function checklistMarkStatus(status) {
  return status === "PASS" || status === "FAIL" ? status : "UNKNOWN";
}

function defaultMarkFilter() {
  return { PASS: true, FAIL: true, UNKNOWN: true };
}

function markFilterIsActive(filter) {
  if (!filter) return false;
  return MARK_STATUSES.some((status) => filter[status] === false);
}

function matrixMarkFiltersActive(filters) {
  return Object.values(filters || {}).some((filter) => markFilterIsActive(filter));
}

function rowMatchesMarkFilters(row, filters) {
  for (const [key, filter] of Object.entries(filters || {})) {
    if (!markFilterIsActive(filter)) continue;
    const status = checklistMarkStatus(checklistItem(row, key)?.status);
    if (!filter[status]) return false;
  }
  return true;
}

function sortMatrixRows(rows, sort) {
  if (sort !== "score-desc" && sort !== "score-asc") return rows || [];
  return (rows || []).map((row, index) => ({ row, index })).sort((a, b) => {
    const aScore = a.row.rental?.score;
    const bScore = b.row.rental?.score;
    const aMissing = aScore == null;
    const bMissing = bScore == null;
    if (aMissing && bMissing) return a.index - b.index;
    if (aMissing) return 1;
    if (bMissing) return -1;
    if (aScore !== bScore) return sort === "score-desc" ? bScore - aScore : aScore - bScore;
    return a.index - b.index;
  }).map((entry) => entry.row);
}

function nextMatrixScoreSort(current) {
  if (current === "score-desc") return "score-asc";
  if (current === "score-asc") return null;
  return "score-desc";
}

function matrixScoreSortLabel(sort) {
  if (sort === "score-desc") return "Score, highest first";
  if (sort === "score-asc") return "Score, lowest first";
  return "Score, household rank order";
}

class HrApp extends HTMLElement {
  constructor() {
    super();
    this.state = {
      authed: false,
      view: "board",
      rentals: [],
      selectedId: null,
      detail: null,
      error: "",
      busy: false,
      compareIds: [],
      chatMessages: [],
      chatDraft: "",
      openDossierSections: [],
      searchDraft: "",
      searchQuery: "",
      statusFilter: "all",
      processRun: null,
      boardLayout: "cards",
      matrixMode: "scan",
      matrixRows: [],
      matrixError: "",
      matrixScoreSort: null,
      matrixMarkFilters: {},
      matrixFilterOpen: null,
      pendingAction: null,
      booting: true,
      dossierDraft: null,
      furniture: [],
    };
    this.searchTimer = null;
    this.searchCaret = null;
    this.processKeyHandler = (e) => {
      if (e.key !== "Escape") return;
      if (this.state.matrixFilterOpen) {
        this.state.matrixFilterOpen = null;
        this.render();
        return;
      }
      if (this.state.dossierDraft?.floorPlanView?.fullscreen) {
        this.setFloorPlanFullscreen(false);
        return;
      }
      this.closeProcessDialog();
    };
    this.floorPlanResizeHandler = () => this.applyFloorPlanView();
    this.matrixFilterFocus = null;
    this.matrixPointerHandler = (e) => {
      if (!this.state.matrixFilterOpen) return;
      if (e.target.closest?.(".matrix-table thead, #matrix-clear-filters, [data-matrix-filter], [data-matrix-filter-menu]")) return;
      this.state.matrixFilterOpen = null;
      if (this.state.view === "board" && this.state.boardLayout === "matrix") this.render();
    };
  }

  async connectedCallback() {
    document.addEventListener("keydown", this.processKeyHandler);
    document.addEventListener("pointerdown", this.matrixPointerHandler);
    window.addEventListener("resize", this.floorPlanResizeHandler);
    this.state.booting = true;
    this.state.pendingAction = { key: "boot", label: "Opening ledger" };
    this.render();
    try {
      const session = await api.session();
      this.state.authed = session.authenticated;
      if (this.state.authed) await this.refresh();
    } catch (err) {
      this.state.error = err.message;
    }
    this.state.booting = false;
    this.state.pendingAction = null;
    this.render();
  }

  disconnectedCallback() {
    this.clearSearchTimer();
    document.removeEventListener("keydown", this.processKeyHandler);
    document.removeEventListener("pointerdown", this.matrixPointerHandler);
    window.removeEventListener("resize", this.floorPlanResizeHandler);
    document.body.classList.remove("floor-plan-fullscreen");
  }

  clearSearchTimer() {
    if (this.searchTimer) {
      clearTimeout(this.searchTimer);
      this.searchTimer = null;
    }
  }

  scheduleSearch() {
    this.clearSearchTimer();
    this.searchTimer = setTimeout(() => {
      this.searchTimer = null;
      this.state.searchQuery = this.state.searchDraft;
      this.render();
    }, 1000);
  }

  captureSearchCaret() {
    const input = this.querySelector("#board-search");
    if (!input || document.activeElement !== input) {
      this.searchCaret = null;
      return;
    }
    this.searchCaret = { start: input.selectionStart, end: input.selectionEnd };
  }

  restoreSearchCaret() {
    const caret = this.searchCaret;
    this.searchCaret = null;
    const input = this.querySelector("#board-search");
    if (!input || !caret) return;
    input.focus();
    const start = Math.max(0, Math.min(caret.start ?? input.value.length, input.value.length));
    const end = Math.max(0, Math.min(caret.end ?? start, input.value.length));
    input.setSelectionRange(start, end);
  }

  pendingBusy() {
    return !!this.state.pendingAction;
  }

  pendingIs(...keys) {
    const key = this.state.pendingAction?.key;
    if (!key) return false;
    return keys.some((item) => key === item || key.startsWith(`${item}:`));
  }

  disabledAttr(force = false) {
    return force || this.pendingBusy() ? "disabled" : "";
  }

  loadingPillHTML(...keys) {
    const pending = this.state.pendingAction;
    if (!pending) return "";
    if (keys.length && !this.pendingIs(...keys)) return "";
    return `<span class="loading-pill" role="status" aria-live="polite"><span class="loading-pill-dot" aria-hidden="true"></span>${escapeHTML(pending.label)}</span>`;
  }

  async withPending(key, label, work) {
    if (this.state.pendingAction) return;
    this.state.pendingAction = { key, label };
    this.state.error = "";
    this.render();
    try {
      await work();
    } catch (err) {
      this.state.error = err.message || "Request failed";
    } finally {
      this.state.pendingAction = null;
      this.render();
    }
  }

  async refresh() {
    this.captureDossierDraft();
    const dirty = this.isDossierDirty();
    const draft = dirty ? this.state.dossierDraft : null;
    this.state.rentals = await api.rentals();
    this.state.furniture = await api.furniture();
    if (this.state.selectedId) {
      this.state.detail = await api.rental(this.state.selectedId);
      this.state.dossierDraft = dirty && draft?.rentalId === this.state.selectedId ? draft : this.adoptDossierDraft(this.state.detail);
    } else {
      this.state.dossierDraft = null;
    }
    const chat = await api.chatState();
    this.state.chatMessages = chat.messages || [];
    if (this.state.boardLayout === "matrix") await this.loadMatrix();
  }

  async loadMatrix() {
    try {
      this.state.matrixRows = await api.matrix();
      this.state.matrixError = "";
    } catch (err) {
      this.state.matrixError = err.message;
    }
  }

  setView(view) {
    if (view !== this.state.view && !this.confirmLeaveDossier()) return;
    if (view !== this.state.view) this.clearDossierDraft();
    this.state.view = view;
    this.render();
  }

  async setBoardLayout(layout) {
    if (layout === this.state.boardLayout || this.pendingBusy()) return;
    this.state.boardLayout = layout;
    if (layout !== "matrix") {
      this.render();
      return;
    }
    await this.withPending("matrix", "Loading matrix", async () => {
      await this.loadMatrix();
    });
  }

  boardPreviewAvailable() {
    return window.innerWidth >= 900;
  }

  async previewRental(id) {
    if (!this.boardPreviewAvailable()) {
      await this.openRental(id);
      return;
    }
    if (id !== this.state.selectedId && !this.confirmLeaveDossier()) return;
    if (id === this.state.selectedId && this.state.detail && this.state.view === "board") return;
    await this.withPending("preview", "Loading preview", async () => {
      this.state.selectedId = id;
      this.state.detail = await api.rental(id);
      this.state.dossierDraft = cloneDossierDraft(this.state.detail);
      this.state.view = "board";
      this.state.openDossierSections = [];
    });
  }

  async openRental(id) {
    if (id !== this.state.selectedId && !this.confirmLeaveDossier()) return;
    await this.withPending("open", "Opening dossier", async () => {
      this.state.selectedId = id;
      this.state.detail = await api.rental(id);
      this.state.dossierDraft = cloneDossierDraft(this.state.detail);
      this.state.view = "dossier";
      this.state.openDossierSections = [];
    });
  }

  captureDossierDraft() {
    const draft = this.state.dossierDraft;
    if (!draft) return;
    const dossier = this.querySelector(".dossier");
    if (!dossier || dossier.dataset.rentalId !== draft.rentalId) return;
    dossier.querySelectorAll("[data-metric]").forEach((input) => {
      const metric = (draft.metrics || []).find((item) => item.key === input.dataset.metric);
      if (metric) metric.value = input.value;
    });
    const notes = dossier.querySelector("#notes");
    if (notes) draft.notes = notes.value;
    const inspectionDate = dossier.querySelector("#inspection-date");
    if (inspectionDate) draft.inspectionDate = inspectionDate.value;
    const floorPlanUrl = dossier.querySelector("#floor-plan-url");
    if (floorPlanUrl) draft.floorPlanUrl = floorPlanUrl.value.trim();
    const calibrationMetres = dossier.querySelector("#calibration-metres");
    if (calibrationMetres) draft.calibrationMetres = calibrationMetres.value;
  }

  isDossierDirty() {
    return dossierDraftIsDirty(this.state.dossierDraft, this.state.detail);
  }

  confirmLeaveDossier() {
    this.captureDossierDraft();
    if (!this.isDossierDirty()) return true;
    return window.confirm("You have unsaved dossier changes. Leave without saving?");
  }

  clearDossierDraft() {
    this.state.dossierDraft = this.state.detail ? cloneDossierDraft(this.state.detail) : null;
  }

  adoptDossierDraft(detail) {
    const prev = this.state.dossierDraft;
    const next = cloneDossierDraft(detail);
    if (prev && next && prev.rentalId === next.rentalId) {
      next.floorPlanView = cloneFloorPlanView(prev.floorPlanView);
    }
    return next;
  }

  ensureDossierDraft() {
    if (!this.state.detail) {
      this.state.dossierDraft = null;
      return;
    }
    if (!this.state.dossierDraft || this.state.dossierDraft.rentalId !== this.state.detail.rental.id) {
      this.state.dossierDraft = cloneDossierDraft(this.state.detail);
    } else if (!this.state.dossierDraft.floorPlanView) {
      this.state.dossierDraft.floorPlanView = emptyFloorPlanView();
    }
  }

  syncSaveButton() {
    const button = this.querySelector("#save-dossier");
    if (!button) return;
    const dirty = this.isDossierDirty();
    button.disabled = this.pendingBusy() || !dirty;
    const hint = this.querySelector("#dossier-unsaved");
    if (hint) hint.hidden = !dirty;
  }

  dossierViewDetail() {
    const detail = this.state.detail;
    const draft = this.state.dossierDraft;
    if (!detail || !draft || draft.rentalId !== detail.rental.id) return detail;
    return {
      ...detail,
      rental: {
        ...detail.rental,
        notes: draft.notes,
        inspectionDate: draft.inspectionDate,
        inspectionStatus: inspectionStatus({ inspectionStatus: draft.inspectionStatus }),
        floorPlanUrl: draft.floorPlanUrl || "",
        floorPlanStored: !!detail.rental.floorPlanStored,
        floorPlanLayout: cloneFloorPlanLayout(draft.floorPlanLayout),
      },
      metrics: draft.metrics,
      checklist: draft.checklist,
    };
  }

  async saveDossier() {
    if (!this.state.selectedId || this.pendingBusy()) return;
    this.captureDossierDraft();
    const draft = this.state.dossierDraft;
    if (!draft) return;
    await this.withPending("save-dossier", "Saving dossier", async () => {
      await api.saveFloorPlan(this.state.selectedId, {
        floorPlanUrl: draft.floorPlanUrl || "",
        floorPlanLayout: cloneFloorPlanLayout(draft.floorPlanLayout),
      });
      this.state.detail = await api.saveDossier(this.state.selectedId, {
        metrics: (draft.metrics || []).map((metric) => ({ key: metric.key, value: metric.value, note: metric.note || "" })),
        items: (draft.checklist || []).map((item) => ({ key: item.key, status: item.status, source: item.source || "inspection", note: item.note || "" })),
        notes: draft.notes,
        inspectionDate: draft.inspectionDate,
        inspectionStatus: inspectionStatus({ inspectionStatus: draft.inspectionStatus }),
      });
      this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
      this.state.rentals = await api.rentals();
      if (this.state.boardLayout === "matrix") await this.loadMatrix();
    });
  }

  isDossierSectionOpen(id) {
    return (this.state.openDossierSections || []).includes(id);
  }

  dossierCard(id, title, summary, body) {
    return `<details class="dossier-card" data-section="${id}"${this.isDossierSectionOpen(id) ? " open" : ""}>
      <summary>
        <span class="dossier-card-copy">
          <span class="dossier-card-title">${title}</span>
          <span class="dossier-card-status">${summary}</span>
        </span>
      </summary>
      <div class="dossier-card-body">${body}</div>
    </details>`;
  }

  setInspectionStatus(status) {
    if (!this.state.dossierDraft || this.pendingBusy()) return;
    this.captureDossierDraft();
    this.state.dossierDraft.inspectionStatus = inspectionStatus({ inspectionStatus: status });
    this.render();
  }

  async setRank(id, value) {
    const rank = value === "" ? null : Number(value);
    await this.withPending("rank", "Saving rank", async () => {
      await api.patchRental(id, { rank });
      await this.refresh();
    });
  }

  render() {
    this.captureSearchCaret();
    this.captureDossierDraft();
    this.ensureDossierDraft();
    document.body.classList.toggle("floor-plan-fullscreen", !!this.state.dossierDraft?.floorPlanView?.fullscreen);
    if (this.state.booting) {
      document.body.classList.remove("floor-plan-fullscreen");
      this.innerHTML = `<div class="login-wrap"><div class="login-card boot-card">
        <div class="kicker">Inspection desk</div>
        <h1>House Reviewer</h1>
        ${this.loadingPillHTML("boot")}
      </div></div>`;
      return;
    }
    if (!this.state.authed) {
      document.body.classList.remove("floor-plan-fullscreen");
      this.innerHTML = `<div class="login-wrap"><form class="login-card" id="login-form">
        <div class="kicker">Inspection desk</div>
        <h1>House Reviewer</h1>
        <p>A field notebook for apartments you are actually going to stand inside.</p>
        <label>Password</label>
        <input type="password" name="password" autocomplete="current-password" ${this.disabledAttr()} />
        <p class="error">${this.state.error || ""}</p>
        <div class="row">
          <button class="btn copper" type="submit" ${this.disabledAttr()}>Open the ledger</button>
          ${this.loadingPillHTML("login")}
        </div>
      </form></div>`;
      this.querySelector("#login-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const password = new FormData(e.target).get("password");
        await this.withPending("login", "Opening ledger", async () => {
          await api.login(password);
          this.state.authed = true;
          await this.refresh();
        });
      });
      return;
    }

    const matrixBoard = this.state.view === "board" && this.state.boardLayout === "matrix";
    this.innerHTML = `<div class="shell${matrixBoard ? " matrix-board" : ""}${this.pendingBusy() ? " is-pending" : ""}">
      <header class="topbar">
        <div class="brand">House Reviewer<span>Rental inspection dossier</span></div>
        <div class="desktop-nav row">
          ${this.navButtons()}
          <button class="btn secondary" id="logout" ${this.disabledAttr()}>Logout</button>
          ${this.loadingPillHTML("logout")}
        </div>
      </header>
      <main class="main">${this.state.error && this.state.view !== "add" ? `<p class="error">${escapeHTML(this.state.error)}</p>` : ""}${this.viewHTML()}</main>
      <nav class="bottom-nav">${this.navButtons()}</nav>
      ${this.processDialogHTML()}
    </div>`;
    this.bind();
    this.restoreSearchCaret();
    this.restoreMatrixFilterFocus();
    this.focusProcessDialog();
  }

  navButtons() {
    return ["board", "add", "compare", "chat"].map((view) => {
      const label = { board: "Board", add: "Add", compare: "Compare", chat: "Chat" }[view];
      return `<button data-view="${view}" class="${this.state.view === view ? "active" : ""}"><span class="nav-label">${label}</span></button>`;
    }).join("");
  }

  viewHTML() {
    if (this.state.view === "add") return this.addHTML();
    if (this.state.view === "compare") return this.compareHTML();
    if (this.state.view === "chat") return this.chatHTML();
    if (this.state.view === "dossier") return this.dossierHTML();
    return this.boardHTML();
  }

  boardHTML() {
    const visible = this.state.rentals.filter((r) => rentalMatchesBoard(r, this.state.searchQuery, this.state.statusFilter));
    const empty = this.state.rentals.length
      ? "No apartments match this search."
      : "No apartments yet. Add a listing URL to start the dossier.";
    const cards = visible.map((r, i) => {
      const selectedCard = this.state.selectedId === r.id ? " selected" : "";
      return `<article class="card${selectedCard}" tabindex="0" data-preview="${escapeHTML(r.id)}" aria-current="${this.state.selectedId === r.id ? "true" : "false"}" style="animation-delay:${i * 40}ms">
      <div class="card-main">
        ${listingPhoto(r, "card-photo")}
        <div class="row" style="justify-content:space-between;flex:1">
          <div>
            <div class="kicker">${r.rank != null ? `Rank ${r.rank} · ` : ""}${r.suburb || r.source}</div>
            <h3>${r.address || r.listingTitle || "Untitled listing"}</h3>
            <div class="meta">${money(r.weeklyRent)} · ${r.bedrooms ?? "?"} bed · ${r.bathrooms ?? "?"} bath</div>
            ${r.inspectionTimes?.length ? `<div class="meta">${escapeHTML(inspectionTimesLabel(r))}</div>` : ""}
            ${rankControlHTML(r, this.state.rentals, this.pendingBusy())}
          </div>
          ${stamp(r.score, r.scoreProvisional)}
        </div>
      </div>
      <div class="card-actions">
        <button type="button" class="btn secondary" data-open="${escapeHTML(r.id)}" ${this.disabledAttr()}>Open</button>
      </div>
      <div class="chips">${chips(r)}</div>
    </article>`;
    }).join("") || `<div class="panel" style="padding:18px">${empty}</div>`;

    const selected = this.state.detail ? this.dossierInner(this.state.detail, { preview: true }) : `<div class="panel" style="padding:18px">Click a property to preview it here.</div>`;
    const matrix = this.state.boardLayout === "matrix";
    const busy = this.state.processRun?.running || this.pendingBusy() ? "disabled" : "";
    return `<div class="board-toolbar">
        <div class="row" style="justify-content:space-between">
          <h2>Viewing board</h2>
          <div class="row">
            <button class="btn" id="process-all" ${busy}>Process all</button>
            ${this.loadingPillHTML("process-all", "open", "preview", "rank")}
          </div>
        </div>
        <div class="board-view-toggle" role="group" aria-label="Board layout">
          <button type="button" class="status-btn ${matrix ? "" : "active"}" data-board-layout="cards" ${this.disabledAttr()}>Cards</button>
          <button type="button" class="status-btn ${matrix ? "active" : ""}" data-board-layout="matrix" ${this.disabledAttr()}>Matrix</button>
          ${matrix ? `<button type="button" class="status-btn ${this.state.matrixMode === "scan" ? "active" : ""}" data-matrix-mode="scan">Scan</button>
          <button type="button" class="status-btn ${this.state.matrixMode === "full" ? "active" : ""}" data-matrix-mode="full">All checklist</button>` : ""}
          ${this.loadingPillHTML("matrix")}
        </div>
        <div class="board-status-filter" role="group" aria-label="Inspection status">
          ${["all", "no", "contacted", "booked", "complete"].map((status) => `<button type="button" class="status-btn ${this.state.statusFilter === status ? "active" : ""}" data-status-filter="${status}">${INSPECTION_STATUS_LABELS[status]}</button>`).join("")}
        </div>
        <label class="board-search">
          <span>Search properties</span>
          <input id="board-search" type="search" autocomplete="off" placeholder="Address, suburb, notes. Use * as a wildcard" value="${escapeHTML(this.state.searchDraft)}" />
        </label>
      </div>
      ${matrix ? this.matrixHTML() : `<div class="grid board">
        <div class="grid">${cards}</div>
        <div class="desktop-only">${window.innerWidth >= 900 ? selected : ""}</div>
      </div>`}`;
  }

  matrixHTML() {
    if (this.pendingIs("matrix")) {
      return `<div class="panel loading-panel">${this.loadingPillHTML("matrix")}</div>`;
    }
    if (this.state.matrixError) return `<div class="panel" style="padding:18px">${escapeHTML(this.state.matrixError)}</div>`;
    const searched = (this.state.matrixRows || []).filter((row) => rentalMatchesBoard(row.rental, this.state.searchQuery, this.state.statusFilter));
    if (!this.state.rentals.length) return `<div class="panel" style="padding:18px">No apartments yet. Add a listing URL to start the dossier.</div>`;
    if (!searched.length) return `<div class="panel" style="padding:18px">No apartments match this search.</div>`;
    const visible = sortMatrixRows(searched.filter((row) => rowMatchesMarkFilters(row, this.state.matrixMarkFilters)), this.state.matrixScoreSort);
    const filtersOn = matrixMarkFiltersActive(this.state.matrixMarkFilters);
    const bar = filtersOn ? `<div class="matrix-filter-bar">
      <span>Checklist filters on</span>
      <button type="button" class="status-btn" id="matrix-clear-filters">Clear filters</button>
    </div>` : "";
    const empty = visible.length ? "" : `<div class="panel" style="padding:18px">No apartments match these checklist filters.</div>`;
    const table = this.state.matrixMode === "full" ? this.fullMatrixHTML(visible) : this.scanMatrixHTML(visible);
    return `${bar}${empty}${table}`;
  }

  matrixMarkFilter(key) {
    return { ...defaultMarkFilter(), ...(this.state.matrixMarkFilters?.[key] || {}) };
  }

  matrixScoreHeadHTML(rowspan = 1) {
    const sort = this.state.matrixScoreSort;
    const indicator = sort === "score-desc" ? "↓" : sort === "score-asc" ? "↑" : "";
    const ariaSort = sort === "score-desc" ? "descending" : sort === "score-asc" ? "ascending" : "none";
    const span = rowspan > 1 ? ` rowspan="${rowspan}"` : "";
    return `<th class="score-col"${span} aria-sort="${ariaSort}">
      <button type="button" class="matrix-sort-btn${sort ? " active" : ""}" data-matrix-score-sort aria-label="${escapeHTML(matrixScoreSortLabel(sort))}">
        <span>Score</span>
        <span class="matrix-sort-ind" aria-hidden="true">${indicator}</span>
      </button>
    </th>`;
  }

  matrixMarkHeadHTML(key, label) {
    const filter = this.matrixMarkFilter(key);
    const active = markFilterIsActive(filter);
    const open = this.state.matrixFilterOpen === key;
    const menu = open ? `<div class="matrix-filter-menu" data-matrix-filter-menu="${escapeHTML(key)}" role="group" aria-label="Filter ${escapeHTML(label)}">
      ${MARK_STATUSES.map((status) => `<label class="matrix-filter-option">
        <input type="checkbox" data-matrix-mark="${escapeHTML(key)}" data-status="${status}" ${filter[status] ? "checked" : ""} />
        <span>${MARK_STATUS_LABELS[status]}</span>
      </label>`).join("")}
    </div>` : "";
    return `<th class="mark-head${active ? " is-filtered" : ""}${open ? " is-filter-open" : ""}">
      <div class="matrix-head">
        <span>${escapeHTML(label)}</span>
        <button type="button" class="matrix-filter-btn${active ? " active" : ""}" data-matrix-filter="${escapeHTML(key)}" aria-expanded="${open ? "true" : "false"}" aria-label="Filter ${escapeHTML(label)}">▾</button>
      </div>
      ${menu}
    </th>`;
  }

  scanMatrixHTML(rows) {
    const body = rows.map((row) => {
      const rental = row.rental;
      const marks = SCAN_MARKS.map((col) => `<td class="mark-cell">${statusMark(checklistItem(row, col.key)?.status, col.label)}</td>`).join("");
      return `<tr data-open="${escapeHTML(rental.id)}" tabindex="0">
        <td class="sticky rank-col">${rental.rank == null ? "—" : rental.rank}</td>
        <td class="sticky property-col">
          <strong>${escapeHTML(rentalTitle(rental))}</strong>
          <div class="meta">${escapeHTML(rental.suburb || rental.source || "")}</div>
        </td>
        <td>${rental.weeklyRent == null ? "Unknown" : `$${Number(rental.weeklyRent).toLocaleString("en-AU")}`}</td>
        <td>${escapeHTML(layoutLabel(rental))}</td>
        <td>${escapeHTML(areaLabel(row))}</td>
        <td>${escapeHTML(outdoorLabel(row))}</td>
        <td>${escapeHTML(parkingLabel(row))}</td>
        ${marks}
        <td>${rental.score == null ? "—" : Math.round(rental.score)}</td>
      </tr>`;
    }).join("");
    return `<div class="matrix-wrap panel">
      <table class="matrix-table">
        <thead>
          <tr>
            <th class="sticky rank-col">Rank</th>
            <th class="sticky property-col">Property</th>
            <th>Rent/wk</th>
            <th>Layout</th>
            <th>Internal area</th>
            <th>Outdoor space</th>
            <th>Parking</th>
            ${SCAN_MARKS.map((col) => this.matrixMarkHeadHTML(col.key, col.label)).join("")}
            ${this.matrixScoreHeadHTML()}
          </tr>
        </thead>
        <tbody>${body}</tbody>
      </table>
    </div>`;
  }

  fullMatrixHTML(rows) {
    const template = rows[0]?.checklist || this.state.matrixRows[0]?.checklist || [];
    const sections = groupedChecklist(template);
    const sectionHeads = sections.map((section) => `<th colspan="${section.items.length}">${escapeHTML(section.name)}</th>`).join("");
    const itemHeads = sections.flatMap((section) => section.items.map((item) => this.matrixMarkHeadHTML(item.key, item.label))).join("");
    const body = rows.map((row) => {
      const rental = row.rental;
      const marks = sections.flatMap((section) => section.items.map((item) => {
        const current = checklistItem(row, item.key);
        return `<td class="mark-cell">${statusMark(current?.status, item.label)}</td>`;
      })).join("");
      return `<tr data-open="${escapeHTML(rental.id)}" tabindex="0">
        <td class="sticky rank-col">${rental.rank == null ? "—" : rental.rank}</td>
        <td class="sticky property-col">
          <strong>${escapeHTML(rentalTitle(rental))}</strong>
          <div class="meta">${escapeHTML(rental.suburb || rental.source || "")}</div>
        </td>
        ${marks}
        <td>${rental.score == null ? "—" : Math.round(rental.score)}</td>
      </tr>`;
    }).join("");
    return `<div class="matrix-wrap panel">
      <table class="matrix-table full">
        <thead>
          <tr>
            <th class="sticky rank-col" rowspan="2">Rank</th>
            <th class="sticky property-col" rowspan="2">Property</th>
            ${sectionHeads}
            ${this.matrixScoreHeadHTML(2)}
          </tr>
          <tr>${itemHeads}</tr>
        </thead>
        <tbody>${body}</tbody>
      </table>
    </div>`;
  }

  restoreMatrixFilterFocus() {
    const focus = this.matrixFilterFocus;
    if (!focus) return;
    this.matrixFilterFocus = null;
    const input = this.querySelector(`[data-matrix-mark="${CSS.escape(focus.key)}"][data-status="${CSS.escape(focus.status)}"]`);
    input?.focus();
  }

  setMatrixMarkFilter(key, status, checked) {
    const next = this.matrixMarkFilter(key);
    next[status] = !!checked;
    if (!markFilterIsActive(next)) {
      const filters = { ...(this.state.matrixMarkFilters || {}) };
      delete filters[key];
      this.state.matrixMarkFilters = filters;
    } else {
      this.state.matrixMarkFilters = { ...(this.state.matrixMarkFilters || {}), [key]: next };
    }
    this.matrixFilterFocus = { key, status };
    this.render();
  }

  addHTML() {
    return `<section class="panel" style="padding:20px">
      <div class="kicker">New candidate</div>
      <h2>Add a listing</h2>
      <p>Paste a realestate.com.au or domain.com.au URL. If the page cannot be read, paste the listing text as well.</p>
      <form id="add-form" class="grid">
        <label>Listing URL</label>
        <input name="url" placeholder="https://www.realestate.com.au/property-apartment-nsw-zetland-433597962" required />
        <label>Listing text, if the fetch is blocked</label>
        <textarea name="pastedText" placeholder="Paste the address, rent, features, and description"></textarea>
        <p class="error">${this.state.error || ""}</p>
        <div class="row">
          <button class="btn copper" ${this.state.busy || this.pendingBusy() ? "disabled" : ""}>${this.state.busy || this.pendingIs("add") ? "Reading listing…" : "Build dossier"}</button>
          ${this.loadingPillHTML("add")}
        </div>
      </form>
    </section>`;
  }

  metricHTML(metric) {
    const ideal = metric.ideal ? `<small>${escapeHTML(metric.ideal)}</small>` : "";
    if (metric.kind === "choice" && (metric.options || []).length) {
      const buttons = metric.options.map((option) => `<button type="button" class="status-btn ${metric.value === option ? "active" : ""}" data-metric-choice="${escapeHTML(metric.key)}" data-value="${escapeHTML(option)}" ${this.disabledAttr()}>${escapeHTML(option)}</button>`).join("");
      return `<div class="metric metric-choice">
        <span>${escapeHTML(metric.label)}</span>
        <div class="status-btns">${buttons}</div>
        ${ideal}
      </div>`;
    }
    const value = metric.value || "";
    let inputType = "text";
    if (metric.kind === "number") inputType = "number";
    if (metric.kind === "date" && (value === "" || /^\d{4}-\d{2}-\d{2}$/.test(value))) inputType = "date";
    return `<label class="metric">${escapeHTML(metric.label)}<input data-metric="${escapeHTML(metric.key)}" type="${inputType}" value="${escapeHTML(value)}" ${this.disabledAttr()} />${ideal}</label>`;
  }

  floorPlanCard(rental, saved) {
    const draft = this.state.dossierDraft;
    const useDraft = !!draft && draft.rentalId === saved.id;
    const layout = cloneFloorPlanLayout((useDraft ? draft.floorPlanLayout : null) || rental.floorPlanLayout);
    const inputUrl = useDraft ? (draft.floorPlanUrl || "") : (saved.floorPlanUrl || "");
    const url = floorPlanDisplaySrc(saved, inputUrl);
    const furniture = this.state.furniture || [];
    const selected = layout.placements.find((item) => item.id === (useDraft ? draft.selectedPlacementId : null)) || null;
    const calibrating = useDraft && !!draft.calibrating;
    const palette = furniture.map((item) => `<button type="button" class="furniture-chip" data-add-furniture="${escapeHTML(item.id)}" ${this.disabledAttr()}>
      <strong>${escapeHTML(item.name)}</strong>
      <span>${item.widthM} × ${item.depthM} m</span>
    </button>`).join("");
    const customDelete = furniture.filter((item) => !item.builtin).map((item) => `<button type="button" class="status-btn" data-delete-furniture="${escapeHTML(item.id)}" ${this.disabledAttr()}>Remove ${escapeHTML(item.name)}</button>`).join("");
    const blobs = layout.placements.map((placement) => {
      const item = furnitureById(furniture, placement.furnitureId);
      if (!item) return "";
      const active = useDraft && placement.id === draft.selectedPlacementId ? " selected" : "";
      return `<button type="button" class="furniture-blob${active}" data-placement="${escapeHTML(placement.id)}" style="left:${placement.x * 100}%;top:${placement.y * 100}%;" ${this.disabledAttr()}>
        <span>${escapeHTML(item.name)}</span>
      </button>`;
    }).join("");
    const view = useDraft ? cloneFloorPlanView(draft.floorPlanView) : emptyFloorPlanView();
    const scalePoints = visibleCalibrationPoints(layout, useDraft ? draft : null, calibrating);
    const storedNotice = saved.floorPlanStored && !inputUrl
      ? `<p class="notice">This floor plan is stored in the app. Upload or paste another image to replace it, or save a listing image URL.</p>`
      : "";
    const stage = url ? `<div class="floor-plan-shell${view.fullscreen ? " fullscreen" : ""}" id="floor-plan-shell">
      <div class="floor-plan-viewbar">
        <button type="button" class="btn secondary" id="floor-plan-zoom-out" ${this.disabledAttr()}>Zoom out</button>
        <button type="button" class="btn secondary" id="floor-plan-zoom-in" ${this.disabledAttr()}>Zoom in</button>
        <button type="button" class="btn secondary" id="floor-plan-zoom-fit" ${this.disabledAttr()}>Fit</button>
        <button type="button" class="btn secondary" id="floor-plan-fullscreen" ${this.disabledAttr()}>${view.fullscreen ? "Exit full screen" : "Full screen"}</button>
      </div>
      <div class="floor-plan-viewport${calibrating ? " calibrating" : ""}${view.zoom > 1 ? " zoomed" : ""}" id="floor-plan-viewport">
        <div class="floor-plan-stage${calibrating ? " calibrating" : ""}" id="floor-plan-stage">
          <img class="floor-plan-image" src="${escapeHTML(url)}" alt="Floor plan for ${escapeHTML(rental.address || rental.listingTitle || "this apartment")}" referrerpolicy="no-referrer" />
          <svg class="floor-plan-scale${calibrating ? " interactive" : ""}" viewBox="0 0 100 100" preserveAspectRatio="none">${calibrationLineMarkup(scalePoints, calibrating)}</svg>
          ${calibrationHandlesMarkup(scalePoints, calibrating)}
          ${blobs}
        </div>
      </div>
      <div class="floor-plan-toolbar">
        <button type="button" class="btn secondary" id="floor-plan-calibrate" ${this.disabledAttr()}>${calibrating ? "Cancel scale" : "Set scale"}</button>
        <label class="metric calibration-metres">Known length (m)
          <input id="calibration-metres" type="number" min="0.1" max="100" step="0.1" value="${escapeHTML((useDraft ? draft.calibrationMetres : rental.floorPlanLayout?.calibration?.metres) || "")}" ${this.disabledAttr()} />
        </label>
        <button type="button" class="btn" id="floor-plan-apply-scale" ${this.disabledAttr()}>Apply scale</button>
        <button type="button" class="btn secondary" id="floor-plan-rotate" ${this.disabledAttr() || !selected ? "disabled" : ""}>Rotate</button>
        <button type="button" class="btn secondary" id="floor-plan-remove" ${this.disabledAttr() || !selected ? "disabled" : ""}>Remove piece</button>
        <button type="button" class="btn copper" id="floor-plan-save" ${this.disabledAttr()}>Save floor plan</button>
        ${this.loadingPillHTML("floor-plan")}
      </div>
    </div>` : `<p class="notice">No floor plan is stored yet. Paste a listing image URL, upload a file, or paste a copied image.</p>`;
    const scaleHint = calibrating
      ? "Drag along a measured wall to draw a horizontal or vertical line, then drag either end to fit."
      : (layout.calibration
        ? `Scale set from a ${layout.calibration.metres} m measurement.`
        : "Scale is unknown. Draw a line along a wall you have measured, then drag either end to fit and enter that length in metres.");
    return this.dossierCard("floor-plan", "Floor plan", floorPlanSummary(saved, saved.floorPlanLayout), `
      <p class="meta">${scaleHint} Furniture sizes use width × depth.</p>
      <label class="metric">Floor plan image URL
        <input id="floor-plan-url" type="url" value="${escapeHTML(inputUrl)}" placeholder="https://i2.au.reastatic.net/..." ${this.disabledAttr()} />
      </label>
      <div class="floor-plan-upload">
        <label class="metric">Upload or paste a copied image
          <input id="floor-plan-file" type="file" accept="image/jpeg,image/png,image/webp,image/gif" ${this.disabledAttr()} />
        </label>
        <button type="button" class="btn secondary" id="floor-plan-clear" ${this.disabledAttr() || !url ? "disabled" : ""}>Remove floor plan</button>
      </div>
      ${storedNotice}
      ${stage}
      <div class="kicker">Household furniture</div>
      <div class="furniture-palette">${palette}</div>
      <form id="furniture-form" class="furniture-form grid">
        <label class="metric">Add a piece
          <input name="name" maxlength="80" placeholder="Sofa" ${this.disabledAttr()} />
        </label>
        <label class="metric">Width (m)
          <input name="widthM" type="number" min="0.1" max="20" step="0.1" ${this.disabledAttr()} />
        </label>
        <label class="metric">Depth (m)
          <input name="depthM" type="number" min="0.1" max="20" step="0.1" ${this.disabledAttr()} />
        </label>
        <button class="btn" ${this.disabledAttr()}>Add furniture</button>
      </form>
      ${customDelete ? `<div class="row">${customDelete}</div>` : ""}
    `);
  }

  dossierHTML() {
    if (!this.state.detail) return this.boardHTML();
    return this.dossierInner(this.state.detail);
  }

  dossierInner(detail, options = {}) {
    const view = this.dossierViewDetail() || detail;
    const r = view.rental;
    const saved = detail.rental;
    const previewOpen = options.preview
      ? `<div class="row preview-open"><button type="button" class="btn" data-open="${escapeHTML(saved.id)}" ${this.disabledAttr()}>Open dossier</button></div>`
      : "";
    const unmet = (detail.flags || []).filter((f) => f.type === "unmet");
    const missing = (detail.flags || []).filter((f) => f.type === "missing");
    const grouped = groupedChecklist(view.checklist);
    const savedGrouped = groupedChecklist(detail.checklist);
    const savedBySection = Object.fromEntries(savedGrouped.map((section) => [section.name, section.items]));
    const renderedSections = new Set();
    const sectionCard = (section, items) => {
      renderedSections.add(section);
      const metrics = metricsForSection(view.metrics, section);
      const savedMetrics = metricsForSection(detail.metrics, section);
      const checks = items.map((item) => `<div class="check-row">
        <div>
          <strong>${item.label}</strong>
          <div class="meta">${item.note || (item.inspectionOnly ? "Verify at inspection" : "From listing if stated")}</div>
        </div>
        <div class="status-btns">
          ${["PASS", "FAIL", "UNKNOWN"].map((st) => `<button class="status-btn ${st.toLowerCase()} ${item.status === st ? "active" : ""}" data-key="${item.key}" data-status="${st}" ${this.disabledAttr()}>${st[0]}</button>`).join("")}
        </div>
      </div>`).join("");
      const metricBlock = metrics.length ? `<div class="metrics">${metrics.map((metric) => this.metricHTML(metric)).join("")}</div>` : "";
      return this.dossierCard(
        `checklist-${sectionSlug(section)}`,
        escapeHTML(section),
        sectionInputSummary(savedBySection[section] || items, savedMetrics),
        `${metricBlock}${checks}`,
      );
    };
    const checklist = DOSSIER_PHASES.map((phase) => {
      const cards = grouped
        .filter((section) => phase.sections.includes(section.name))
        .map((section) => sectionCard(section.name, section.items))
        .join("");
      if (!cards) return "";
      return `<div class="dossier-phase"><div class="kicker">${escapeHTML(phase.label)}</div>${cards}</div>`;
    }).join("") + grouped
      .filter((section) => !renderedSections.has(section.name))
      .map((section) => sectionCard(section.name, section.items))
      .join("");
    const leftoverMetrics = (view.metrics || []).filter((metric) => !grouped.some((section) => section.name === metric.section));
    const leftoverCard = leftoverMetrics.length ? this.dossierCard(
      "metrics-other",
      "Other metrics",
      metricsSummary(leftoverMetrics),
      `<div class="metrics">${leftoverMetrics.map((metric) => this.metricHTML(metric)).join("")}</div>`,
    ) : "";

    const pasteBox = r.scrapeStatus === "blocked" ? `<form id="paste-form" class="notice grid">
      <strong>The listing page could not be read automatically.</strong>
      <textarea name="pastedText" placeholder="Paste the listing text"></textarea>
      <div class="row">
        <button class="btn" ${this.disabledAttr()}>Extract from pasted text</button>
        ${this.loadingPillHTML("paste")}
      </div>
    </form>` : "";

    return `<article class="dossier" data-rental-id="${escapeHTML(saved.id)}">
      ${previewOpen}
      ${listingPhoto(r, "dossier-photo")}
      <div class="dossier-head">
        <div>
          <div class="kicker">${r.source} · ${r.scrapeStatus}${r.rank != null ? ` · Rank ${r.rank}` : ""}</div>
          <h2>${r.address || r.listingTitle || "Apartment dossier"}</h2>
          <div class="meta">${money(r.weeklyRent)} · ${r.bedrooms ?? "?"} bed · ${r.bathrooms ?? "?"} bath · ${studyLabel(r)}</div>
          ${rankControlHTML(r, this.state.rentals, this.pendingBusy())}
          ${this.loadingPillHTML("rank")}
          <div class="chips">${chips(saved)}</div>
          ${inspectionTimesHTML(r)}
          <p>${r.listingDescription ? r.listingDescription.slice(0, 420) : ""}</p>
        </div>
        ${stamp(saved.score, saved.scoreProvisional)}
      </div>
      ${pasteBox}
      ${this.dossierCard("flags", "Flags", flagsSummary(unmet, missing), `
        <div class="kicker">Flags before any recommendation</div>
        <h3>Unmet requirements</h3>
        ${unmet.length ? `<ul class="flag-list">${unmet.map((f) => `<li><strong>${f.label}</strong>${f.reason}</li>`).join("")}</ul>` : `<p>No confirmed unmet hard requirements.</p>`}
        <h3>Missing information</h3>
        ${missing.length ? `<ul class="flag-list">${missing.map((f) => `<li><strong>${f.label}</strong>${f.reason}</li>`).join("")}</ul>` : `<p>No missing information flagged.</p>`}
      `)}
      <div class="row">
        <button class="btn copper" id="process-one" ${this.disabledAttr()}>Process score</button>
        <a class="btn secondary" href="${r.url}" target="_blank" rel="noreferrer">Open listing</a>
        <button class="btn danger" id="delete-listing" type="button" ${this.disabledAttr()}>Delete listing</button>
        ${this.loadingPillHTML("process-one")}
        ${this.loadingPillHTML("delete-listing")}
      </div>
      ${saved.recommendation ? `<p class="notice">${saved.recommendation}</p>` : ""}
      ${this.floorPlanCard(r, saved)}
      ${checklist}
      ${leftoverCard}
      ${this.dossierCard("notes", "Inspection notes", notesSummary(saved), `
        <div class="booked-toggle">
          <span class="kicker">Inspection status</span>
          <div class="status-btns">
            <button class="status-btn unknown ${inspectionStatus(r) === "no" ? "active" : ""}" data-inspection-status="no" type="button" ${this.disabledAttr()}>No</button>
            <button class="status-btn pass ${inspectionStatus(r) === "contacted" ? "active" : ""}" data-inspection-status="contacted" type="button" ${this.disabledAttr()}>Contacted</button>
            <button class="status-btn pass ${inspectionStatus(r) === "booked" ? "active" : ""}" data-inspection-status="booked" type="button" ${this.disabledAttr()}>Booked</button>
            <button class="status-btn pass ${inspectionStatus(r) === "complete" ? "active" : ""}" data-inspection-status="complete" type="button" ${this.disabledAttr()}>Complete</button>
          </div>
        </div>
        <input id="inspection-date" type="${inspectionDateInputType(r.inspectionDate)}" value="${escapeHTML(r.inspectionDate || "")}" ${this.disabledAttr()} />
        <textarea id="notes" ${this.disabledAttr()}>${escapeHTML(r.notes || "")}</textarea>
      `)}
      <div class="dossier-save">
        <div class="row">
          <button class="btn copper" id="save-dossier" ${this.disabledAttr() || !this.isDossierDirty() ? "disabled" : ""}>Save</button>
          <span class="kicker" id="dossier-unsaved" ${this.isDossierDirty() ? "" : "hidden"}>Unsaved changes</span>
          ${this.loadingPillHTML("save-dossier")}
        </div>
      </div>
    </article>`;
  }

  compareHTML() {
    const selected = this.state.rentals.filter((r) => this.state.compareIds.includes(r.id));
    return `<section>
      <h2>Compare apartments</h2>
      <div class="chips">${this.state.rentals.map((r) => `<button class="chip ${this.state.compareIds.includes(r.id) ? "pass" : ""}" data-compare="${r.id}">${r.address || r.listingTitle || "Listing"}</button>`).join("")}</div>
      <div class="row" style="margin:12px 0">
        <button class="btn" id="process-all" ${this.state.processRun?.running || this.pendingBusy() ? "disabled" : ""}>Process all</button>
        ${this.loadingPillHTML("process-all")}
      </div>
      ${selected.length < 2 ? `<p>Select at least two apartments.</p>` : `<table class="compare-table">
        <thead><tr><th></th>${selected.map((r) => `<th>${r.address || "Listing"}</th>`).join("")}</tr></thead>
        <tbody>
          <tr><td>Rank</td>${selected.map((r) => `<td>${r.rank == null ? "Unranked" : r.rank}</td>`).join("")}</tr>
          <tr><td>Score</td>${selected.map((r) => `<td>${r.score == null ? "—" : Math.round(r.score)}${r.scoreProvisional ? " provisional" : ""}</td>`).join("")}</tr>
          <tr><td>Rent</td>${selected.map((r) => `<td>${money(r.weeklyRent)}</td>`).join("")}</tr>
          <tr><td>Inspection times</td>${selected.map((r) => `<td>${escapeHTML(inspectionTimesLabel(r))}</td>`).join("")}</tr>
          <tr><td>Unmet</td>${selected.map((r) => `<td>${r.unmetCount}</td>`).join("")}</tr>
          <tr><td>Missing</td>${selected.map((r) => `<td>${r.missingCount}</td>`).join("")}</tr>
          <tr><td>Recommendation</td>${selected.map((r) => `<td>${r.recommendation || "Not processed"}</td>`).join("")}</tr>
        </tbody>
      </table>`}
    </section>`;
  }

  chatHTML() {
    return `<div class="workspace">
      <section class="panel" style="padding:18px">
        <h2>Apartment counsel</h2>
        <div class="chips">${this.state.rentals.map((r) => `<button class="chip ${this.state.compareIds.includes(r.id) ? "pass" : ""}" data-compare="${r.id}">${r.address || "Listing"}</button>`).join("")}</div>
        <div class="chat-log" id="chat-log">${this.state.chatMessages.map((m) => `<div class="bubble ${m.role}">${escapeHTML(m.content)}</div>`).join("") || "<p>Ask which apartment is stronger, or what still needs checking.</p>"}</div>
        <form id="chat-form" class="grid" style="margin-top:12px">
          <textarea name="message" placeholder="Compare Zetland and the Domain listing against the checklist" ${this.disabledAttr()}>${this.state.chatDraft}</textarea>
          <div class="row">
            <button class="btn copper" ${this.disabledAttr()}>Send</button>
            ${this.loadingPillHTML("chat")}
          </div>
        </form>
      </section>
      <aside class="chat-rail panel" style="padding:18px">
        <div class="kicker">Keep flags in view</div>
        ${this.state.rentals.map((r) => `<p><strong>${r.address || "Listing"}</strong><br>${rankLabel(r)} · ${r.unmetCount} unmet · ${r.missingCount} missing</p>`).join("")}
      </aside>
    </div>`;
  }

  processDialogHTML() {
    const run = this.state.processRun;
    if (!run?.open) return "";
    const closeDisabled = run.running ? "disabled" : "";
    const items = run.items || [];
    const list = items.length
      ? `<ol class="process-list">${items.map((item, i) => `<li class="process-item ${item.status}${run.running && i === run.currentIndex ? " current" : ""}">
          <div>
            <strong>${escapeHTML(item.label)}</strong>
            ${item.error ? `<div class="meta">${escapeHTML(item.error)}</div>` : ""}
          </div>
          <span class="process-status">${escapeHTML(processStatusLabel(item))}</span>
        </li>`).join("")}</ol>`
      : `<p>No apartments to process.</p>`;
    return `<div class="process-overlay" id="process-overlay">
      <section class="process-dialog panel" id="process-dialog" role="dialog" aria-modal="true" aria-labelledby="process-dialog-title" tabindex="-1">
        <div class="kicker">Scoring desk</div>
        <h2 id="process-dialog-title">Process all</h2>
        <p class="process-dialog-status">${escapeHTML(run.summary || "")}</p>
        ${list}
        <div class="row">
          <button class="btn" id="process-dialog-close" ${closeDisabled}>Close</button>
        </div>
      </section>
    </div>`;
  }

  focusProcessDialog() {
    const dialog = this.querySelector("#process-dialog");
    if (!dialog) return;
    const closeBtn = this.querySelector("#process-dialog-close");
    if (!this.state.processRun?.running && closeBtn && !closeBtn.disabled) {
      closeBtn.focus();
      return;
    }
    dialog.focus();
  }

  closeProcessDialog() {
    if (!this.state.processRun?.open || this.state.processRun.running) return;
    this.state.processRun = null;
    this.render();
  }

  async startProcessAll() {
    if (this.state.processRun?.running || this.pendingBusy()) return;
    const items = (this.state.rentals || []).map((rental) => ({
      id: rental.id,
      label: rentalTitle(rental),
      status: "pending",
      score: rental.score ?? null,
      error: "",
    }));
    this.state.processRun = {
      open: true,
      running: items.length > 0,
      currentIndex: 0,
      items,
      summary: items.length
        ? `Queued ${items.length} apartment${items.length === 1 ? "" : "s"}`
        : "No apartments to process.",
    };
    this.state.pendingAction = items.length ? { key: "process-all", label: "Scoring apartments" } : null;
    this.render();
    if (!items.length) return;

    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      item.status = "running";
      this.state.processRun.currentIndex = i;
      this.state.processRun.summary = `Scoring ${i + 1} of ${items.length}: ${item.label}`;
      this.render();
      try {
        const detail = await api.processOne(item.id);
        item.status = "done";
        item.score = detail?.rental?.score ?? null;
        item.error = "";
      } catch (err) {
        item.status = "failed";
        item.error = err.message || "Request failed";
      }
      this.render();
    }

    const failed = items.filter((item) => item.status === "failed").length;
    const done = items.filter((item) => item.status === "done").length;
    this.state.processRun.running = false;
    this.state.processRun.summary = failed
      ? `Finished ${done} scored, ${failed} failed.`
      : `Finished ${done} apartment${done === 1 ? "" : "s"}.`;
    try {
      await this.refresh();
    } catch (err) {
      this.state.error = err.message;
    }
    this.state.pendingAction = null;
    this.render();
  }

  floorPlanDraft() {
    return this.state.dossierDraft;
  }

  layoutFloorPlanBlobs() {
    const stage = this.querySelector("#floor-plan-stage");
    const img = stage?.querySelector(".floor-plan-image");
    const draft = this.floorPlanDraft();
    if (!stage || !img || !draft || !img.naturalWidth || !img.naturalHeight) return;
    const layout = draft.floorPlanLayout || emptyFloorPlanLayout();
    let metresPerPixel = 12 / img.naturalWidth;
    const cal = layout.calibration;
    if (cal) {
      const dx = (cal.x2 - cal.x1) * img.naturalWidth;
      const dy = (cal.y2 - cal.y1) * img.naturalHeight;
      const px = Math.hypot(dx, dy);
      if (px >= 1 && cal.metres > 0) metresPerPixel = cal.metres / px;
    }
    stage.querySelectorAll("[data-placement]").forEach((blob) => {
      const placement = (layout.placements || []).find((item) => item.id === blob.dataset.placement);
      const furniture = furnitureById(this.state.furniture, placement?.furnitureId);
      if (!placement || !furniture) return;
      const widthPx = furniture.widthM / metresPerPixel;
      const depthPx = furniture.depthM / metresPerPixel;
      blob.style.width = `${(widthPx / img.naturalWidth) * 100}%`;
      blob.style.height = `${(depthPx / img.naturalHeight) * 100}%`;
      blob.style.transform = `translate(-50%, -50%) rotate(${placement.rotation || 0}deg)`;
    });
  }

  floorPlanView() {
    const draft = this.floorPlanDraft();
    if (!draft) return emptyFloorPlanView();
    if (!draft.floorPlanView) draft.floorPlanView = emptyFloorPlanView();
    return draft.floorPlanView;
  }

  clampFloorPlanPan() {
    const view = this.floorPlanView();
    const viewport = this.querySelector("#floor-plan-viewport");
    const stage = this.querySelector("#floor-plan-stage");
    if (!viewport || !stage) return;
    const vw = viewport.clientWidth;
    const vh = viewport.clientHeight;
    const sw = stage.offsetWidth * view.zoom;
    const sh = stage.offsetHeight * view.zoom;
    if (sw <= vw + 0.5) view.panX = (vw - sw) / 2;
    else view.panX = Math.min(0, Math.max(vw - sw, view.panX));
    if (sh <= vh + 0.5) view.panY = (vh - sh) / 2;
    else view.panY = Math.min(0, Math.max(vh - sh, view.panY));
  }

  applyFloorPlanView() {
    const draft = this.floorPlanDraft();
    const viewport = this.querySelector("#floor-plan-viewport");
    const stage = this.querySelector("#floor-plan-stage");
    const img = stage?.querySelector(".floor-plan-image");
    const shell = this.querySelector("#floor-plan-shell");
    if (!draft || !viewport || !stage) {
      document.body.classList.remove("floor-plan-fullscreen");
      return;
    }
    const view = this.floorPlanView();
    view.zoom = clampFloorPlanZoom(view.zoom);
    shell?.classList.toggle("fullscreen", !!view.fullscreen);
    document.body.classList.toggle("floor-plan-fullscreen", !!view.fullscreen);
    viewport.classList.toggle("zoomed", view.zoom > 1.01);
    viewport.classList.toggle("calibrating", !!draft.calibrating);
    if (img?.naturalWidth && !view.fullscreen) {
      viewport.style.height = `${img.offsetHeight}px`;
    } else {
      viewport.style.height = "";
    }
    this.clampFloorPlanPan();
    stage.style.transform = `translate(${view.panX}px, ${view.panY}px) scale(${view.zoom})`;
    const fullscreenBtn = this.querySelector("#floor-plan-fullscreen");
    if (fullscreenBtn) fullscreenBtn.textContent = view.fullscreen ? "Exit full screen" : "Full screen";
  }

  setFloorPlanZoom(nextZoom, origin) {
    const view = this.floorPlanView();
    const viewport = this.querySelector("#floor-plan-viewport");
    if (!viewport) return;
    const rect = viewport.getBoundingClientRect();
    const mx = origin ? origin.x - rect.left : rect.width / 2;
    const my = origin ? origin.y - rect.top : rect.height / 2;
    const zoom = clampFloorPlanZoom(nextZoom);
    const sx = (mx - view.panX) / view.zoom;
    const sy = (my - view.panY) / view.zoom;
    view.zoom = zoom;
    view.panX = mx - sx * zoom;
    view.panY = my - sy * zoom;
    this.applyFloorPlanView();
  }

  fitFloorPlanView() {
    const view = this.floorPlanView();
    view.zoom = 1;
    view.panX = 0;
    view.panY = 0;
    this.applyFloorPlanView();
  }

  setFloorPlanFullscreen(fullscreen) {
    const view = this.floorPlanView();
    view.fullscreen = !!fullscreen;
    this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
    this.render();
  }

  stagePoint(event, stage) {
    const img = stage.querySelector(".floor-plan-image") || stage;
    const rect = img.getBoundingClientRect();
    const width = rect.width || 1;
    const height = rect.height || 1;
    const x = (event.clientX - rect.left) / width;
    const y = (event.clientY - rect.top) / height;
    return {
      x: clampUnit(x),
      y: clampUnit(y),
    };
  }

  paintCalibration(points) {
    const stage = this.querySelector("#floor-plan-stage");
    const svg = stage?.querySelector(".floor-plan-scale");
    if (!stage || !svg) return;
    svg.innerHTML = calibrationLineMarkup(points, true);
    const handles = [...stage.querySelectorAll("[data-handle]")];
    if (handles.length !== 2 && points?.length === 2) {
      handles.forEach((handle) => handle.remove());
      stage.insertAdjacentHTML("beforeend", calibrationHandlesMarkup(points, true));
      return;
    }
    handles.forEach((handle) => {
      const point = points?.[Number(handle.dataset.handle)];
      if (!point) return;
      handle.style.left = `${point.x * 100}%`;
      handle.style.top = `${point.y * 100}%`;
    });
  }

  bindFloorPlan() {
    const draft = this.floorPlanDraft();
    if (!draft) return;
    this.layoutFloorPlanBlobs();
    this.applyFloorPlanView();
    this.querySelector("#floor-plan-zoom-out")?.addEventListener("click", () => {
      this.setFloorPlanZoom(this.floorPlanView().zoom / 1.25);
    });
    this.querySelector("#floor-plan-zoom-in")?.addEventListener("click", () => {
      this.setFloorPlanZoom(this.floorPlanView().zoom * 1.25);
    });
    this.querySelector("#floor-plan-zoom-fit")?.addEventListener("click", () => this.fitFloorPlanView());
    this.querySelector("#floor-plan-fullscreen")?.addEventListener("click", () => {
      this.captureDossierDraft();
      this.setFloorPlanFullscreen(!this.floorPlanView().fullscreen);
    });
    this.querySelector("#floor-plan-url")?.addEventListener("input", (e) => {
      draft.floorPlanUrl = e.target.value.trim();
      this.syncSaveButton();
    });
    this.querySelector("#floor-plan-url")?.addEventListener("change", () => this.render());
    this.querySelector("#floor-plan-file")?.addEventListener("change", (e) => {
      const file = e.target.files && e.target.files[0];
      if (file) this.uploadFloorPlanFile(file);
    });
    this.querySelector("#floor-plan-clear")?.addEventListener("click", () => this.clearFloorPlan());
    this.querySelector('[data-section="floor-plan"]')?.addEventListener("paste", (e) => {
      const item = [...(e.clipboardData?.items || [])].find((entry) => entry.type.startsWith("image/"));
      const file = item?.getAsFile();
      if (!file) return;
      e.preventDefault();
      this.uploadFloorPlanFile(file);
    });
    this.querySelector("#calibration-metres")?.addEventListener("input", (e) => {
      draft.calibrationMetres = e.target.value;
    });
    this.querySelector("#floor-plan-calibrate")?.addEventListener("click", () => {
      this.captureDossierDraft();
      draft.calibrating = !draft.calibrating;
      if (draft.calibrating) {
        const existing = draft.floorPlanLayout?.calibration;
        if (existing) {
          const snapped = snapExistingCalibration(existing);
          draft.calibrationPoints = snapped.points;
          draft.calibrationAxis = snapped.axis;
        } else {
          draft.calibrationPoints = [];
          draft.calibrationAxis = null;
        }
      } else {
        draft.calibrationPoints = [];
        draft.calibrationAxis = null;
      }
      this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      this.render();
    });
    this.querySelector("#floor-plan-apply-scale")?.addEventListener("click", () => {
      this.captureDossierDraft();
      const metres = Number(draft.calibrationMetres);
      const points = draft.calibrationPoints || [];
      const existing = draft.floorPlanLayout?.calibration;
      const line = points.length === 2 ? points : (existing ? [{ x: existing.x1, y: existing.y1 }, { x: existing.x2, y: existing.y2 }] : []);
      if (!(metres > 0) || line.length !== 2 || calibrationLineLength(line) < FLOOR_PLAN_MIN_LINE) {
        this.state.error = "Draw a horizontal or vertical line on the plan and enter the measured length in metres.";
        this.render();
        return;
      }
      draft.floorPlanLayout = cloneFloorPlanLayout(draft.floorPlanLayout);
      draft.floorPlanLayout.calibration = { x1: line[0].x, y1: line[0].y, x2: line[1].x, y2: line[1].y, metres };
      draft.calibrating = false;
      draft.calibrationPoints = [];
      draft.calibrationAxis = null;
      this.state.error = "";
      this.render();
    });
    this.querySelectorAll("[data-add-furniture]").forEach((btn) => btn.addEventListener("click", () => {
      this.captureDossierDraft();
      const id = `p${Date.now().toString(16)}${Math.random().toString(16).slice(2, 8)}`;
      draft.floorPlanLayout = cloneFloorPlanLayout(draft.floorPlanLayout);
      draft.floorPlanLayout.placements.push({
        id,
        furnitureId: btn.dataset.addFurniture,
        x: 0.5,
        y: 0.5,
        rotation: 0,
      });
      draft.selectedPlacementId = id;
      this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      this.render();
    }));
    this.querySelector("#floor-plan-rotate")?.addEventListener("click", () => {
      const placement = (draft.floorPlanLayout?.placements || []).find((item) => item.id === draft.selectedPlacementId);
      if (!placement) return;
      placement.rotation = ((placement.rotation || 0) + 90) % 360;
      this.render();
    });
    this.querySelector("#floor-plan-remove")?.addEventListener("click", () => {
      if (!draft.selectedPlacementId) return;
      draft.floorPlanLayout = cloneFloorPlanLayout(draft.floorPlanLayout);
      draft.floorPlanLayout.placements = draft.floorPlanLayout.placements.filter((item) => item.id !== draft.selectedPlacementId);
      draft.selectedPlacementId = null;
      this.render();
    });
    this.querySelector("#floor-plan-save")?.addEventListener("click", () => this.saveFloorPlan());
    this.querySelector("#furniture-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      await this.withPending("floor-plan", "Adding furniture", async () => {
        await api.createFurniture({
          name: fd.get("name"),
          widthM: Number(fd.get("widthM")),
          depthM: Number(fd.get("depthM")),
        });
        this.state.furniture = await api.furniture();
        this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      });
    });
    this.querySelectorAll("[data-delete-furniture]").forEach((btn) => btn.addEventListener("click", async () => {
      await this.withPending("floor-plan", "Removing furniture", async () => {
        await api.deleteFurniture(btn.dataset.deleteFurniture);
        this.state.furniture = await api.furniture();
        if (this.state.selectedId) {
          this.state.detail = await api.rental(this.state.selectedId);
          this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
        }
        this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      });
    }));
    const stage = this.querySelector("#floor-plan-stage");
    const viewport = this.querySelector("#floor-plan-viewport");
    if (!stage || !viewport) return;
    this.bindFloorPlanViewport(draft, stage, viewport);
  }

  bindFloorPlanViewport(draft, stage, viewport) {
    const pointers = new Map();
    let gesture = null;

    const pinchDistance = () => {
      const pts = [...pointers.values()];
      if (pts.length < 2) return 0;
      return Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
    };
    const pinchOrigin = () => {
      const pts = [...pointers.values()];
      return { x: (pts[0].x + pts[1].x) / 2, y: (pts[0].y + pts[1].y) / 2 };
    };

    const startGesture = (next) => {
      gesture = next;
    };

    viewport.addEventListener("wheel", (e) => {
      e.preventDefault();
      const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;
      this.setFloorPlanZoom(this.floorPlanView().zoom * factor, { x: e.clientX, y: e.clientY });
    }, { passive: false });

    viewport.addEventListener("pointerdown", (e) => {
      if (this.pendingBusy()) return;
      pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
      try { viewport.setPointerCapture(e.pointerId); } catch {}
      if (pointers.size === 2) {
        startGesture({
          type: "pinch",
          distance: pinchDistance() || 1,
          zoom: this.floorPlanView().zoom,
        });
        return;
      }
      const handle = e.target.closest("[data-handle]");
      if (handle && draft.calibrating) {
        e.preventDefault();
        startGesture({ type: "handle", index: Number(handle.dataset.handle) });
        return;
      }
      if (e.target.closest(".floor-plan-scale-hit") && draft.calibrating && (draft.calibrationPoints || []).length === 2) {
        e.preventDefault();
        startGesture({
          type: "slide",
          origin: this.stagePoint(e, stage),
          points: draft.calibrationPoints.map((point) => ({ ...point })),
        });
        return;
      }
      const blob = e.target.closest("[data-placement]");
      if (blob && !draft.calibrating) {
        e.preventDefault();
        draft.selectedPlacementId = blob.dataset.placement;
        blob.classList.add("selected");
        startGesture({ type: "furniture", id: blob.dataset.placement, blob });
        return;
      }
      if (draft.calibrating && (draft.calibrationPoints || []).length !== 2) {
        e.preventDefault();
        const point = this.stagePoint(e, stage);
        startGesture({ type: "draw", start: point });
        draft.calibrationPoints = [point, point];
        this.paintCalibration(draft.calibrationPoints);
        return;
      }
      if (draft.calibrating && this.floorPlanView().zoom <= 1.01 && !this.floorPlanView().fullscreen) {
        e.preventDefault();
        const point = this.stagePoint(e, stage);
        startGesture({ type: "draw", start: point });
        draft.calibrationPoints = [point, point];
        draft.calibrationAxis = null;
        this.paintCalibration(draft.calibrationPoints);
        return;
      }
      if (this.floorPlanView().zoom > 1.01 || this.floorPlanView().fullscreen) {
        e.preventDefault();
        startGesture({
          type: "pan",
          x: e.clientX,
          y: e.clientY,
          panX: this.floorPlanView().panX,
          panY: this.floorPlanView().panY,
        });
      }
    });

    viewport.addEventListener("pointermove", (e) => {
      if (pointers.has(e.pointerId)) pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
      if (!gesture) return;
      if (gesture.type === "pinch" && pointers.size >= 2) {
        const distance = pinchDistance();
        if (distance > 0) this.setFloorPlanZoom(gesture.zoom * (distance / gesture.distance), pinchOrigin());
        return;
      }
      if (gesture.type === "pan") {
        const view = this.floorPlanView();
        view.panX = gesture.panX + (e.clientX - gesture.x);
        view.panY = gesture.panY + (e.clientY - gesture.y);
        this.applyFloorPlanView();
        return;
      }
      if (gesture.type === "furniture") {
        const point = this.stagePoint(e, stage);
        const placement = (draft.floorPlanLayout?.placements || []).find((item) => item.id === gesture.id);
        if (!placement) return;
        placement.x = point.x;
        placement.y = point.y;
        gesture.blob.style.left = `${point.x * 100}%`;
        gesture.blob.style.top = `${point.y * 100}%`;
        this.syncSaveButton();
        return;
      }
      if (gesture.type === "draw") {
        const snapped = snapDrawnCalibration(gesture.start, this.stagePoint(e, stage));
        draft.calibrationAxis = snapped.axis;
        draft.calibrationPoints = snapped.points;
        this.paintCalibration(snapped.points);
        return;
      }
      if (gesture.type === "handle") {
        const point = this.stagePoint(e, stage);
        const points = (draft.calibrationPoints || []).map((item) => ({ ...item }));
        if (points.length !== 2) return;
        const axis = draft.calibrationAxis || calibrationAxisForPoints(points[0], points[1]);
        draft.calibrationAxis = axis;
        if (axis === "h") points[gesture.index] = { x: point.x, y: points[1 - gesture.index].y };
        else points[gesture.index] = { x: points[1 - gesture.index].x, y: point.y };
        draft.calibrationPoints = points;
        this.paintCalibration(points);
        return;
      }
      if (gesture.type === "slide") {
        const point = this.stagePoint(e, stage);
        let dx = point.x - gesture.origin.x;
        let dy = point.y - gesture.origin.y;
        const xs = gesture.points.map((item) => item.x);
        const ys = gesture.points.map((item) => item.y);
        dx = Math.max(-Math.min(...xs), Math.min(1 - Math.max(...xs), dx));
        dy = Math.max(-Math.min(...ys), Math.min(1 - Math.max(...ys), dy));
        draft.calibrationPoints = gesture.points.map((item) => ({ x: item.x + dx, y: item.y + dy }));
        this.paintCalibration(draft.calibrationPoints);
      }
    });

    const endPointer = (e) => {
      pointers.delete(e.pointerId);
      if (pointers.size < 2 && gesture?.type === "pinch") gesture = pointers.size === 1 ? { type: "pan", x: [...pointers.values()][0].x, y: [...pointers.values()][0].y, panX: this.floorPlanView().panX, panY: this.floorPlanView().panY } : null;
      if (pointers.size > 0) return;
      if (!gesture) return;
      const ended = gesture;
      gesture = null;
      if (ended.type === "draw") {
        if (calibrationLineLength(draft.calibrationPoints) < FLOOR_PLAN_MIN_LINE) {
          const existing = draft.floorPlanLayout?.calibration;
          if (existing) {
            const snapped = snapExistingCalibration(existing);
            draft.calibrationPoints = snapped.points;
            draft.calibrationAxis = snapped.axis;
          } else {
            draft.calibrationPoints = [];
            draft.calibrationAxis = null;
          }
        }
        this.render();
        return;
      }
      if (ended.type === "handle" || ended.type === "slide" || ended.type === "furniture") {
        this.render();
      }
    };

    viewport.addEventListener("pointerup", endPointer);
    viewport.addEventListener("pointercancel", endPointer);
  }

  async saveFloorPlan() {
    if (!this.state.selectedId || this.pendingBusy()) return;
    this.captureDossierDraft();
    const draft = this.state.dossierDraft;
    if (!draft) return;
    await this.withPending("floor-plan", "Saving floor plan", async () => {
      this.state.detail = await api.saveFloorPlan(this.state.selectedId, {
        floorPlanUrl: draft.floorPlanUrl || "",
        floorPlanLayout: cloneFloorPlanLayout(draft.floorPlanLayout),
      });
      this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
      this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      this.state.rentals = await api.rentals();
    });
  }

  async uploadFloorPlanFile(file) {
    if (!this.state.selectedId || this.pendingBusy() || !file) return;
    this.captureDossierDraft();
    const draft = this.state.dossierDraft;
    await this.withPending("floor-plan", "Uploading floor plan", async () => {
      this.state.detail = await api.uploadFloorPlan(this.state.selectedId, file);
      if (draft?.floorPlanLayout) {
        this.state.detail = await api.saveFloorPlan(this.state.selectedId, {
          floorPlanUrl: "",
          floorPlanLayout: cloneFloorPlanLayout(draft.floorPlanLayout),
        });
      }
      this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
      this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      this.state.rentals = await api.rentals();
    });
  }

  async clearFloorPlan() {
    if (!this.state.selectedId || this.pendingBusy()) return;
    this.captureDossierDraft();
    const draft = this.state.dossierDraft;
    await this.withPending("floor-plan", "Removing floor plan", async () => {
      this.state.detail = await api.deleteFloorPlanImage(this.state.selectedId);
      this.state.detail = await api.saveFloorPlan(this.state.selectedId, {
        floorPlanUrl: "",
        floorPlanLayout: cloneFloorPlanLayout(draft?.floorPlanLayout || this.state.detail.rental.floorPlanLayout),
      });
      this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
      this.state.openDossierSections = [...new Set([...(this.state.openDossierSections || []), "floor-plan"])];
      this.state.rentals = await api.rentals();
    });
  }

  bind() {
    this.querySelectorAll("[data-view]").forEach((btn) => btn.addEventListener("click", () => this.setView(btn.dataset.view)));
    this.querySelector("#logout")?.addEventListener("click", async () => {
      if (!this.confirmLeaveDossier()) return;
      await this.withPending("logout", "Signing out", async () => {
        await api.logout();
        this.clearSearchTimer();
        this.state.authed = false;
        this.state.dossierDraft = null;
      });
    });
    this.querySelector("#board-search")?.addEventListener("input", (e) => {
      this.state.searchDraft = e.target.value;
      this.scheduleSearch();
    });
    this.querySelectorAll("[data-preview]").forEach((card) => {
      card.addEventListener("click", (e) => {
        if (e.target.closest("[data-rank-control], [data-open]")) return;
        this.previewRental(card.dataset.preview);
      });
      card.addEventListener("keydown", (e) => {
        if (e.target.closest("[data-rank-control], [data-open]")) return;
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          this.previewRental(card.dataset.preview);
        }
      });
    });
    this.querySelectorAll("button[data-open]").forEach((control) => control.addEventListener("click", (e) => {
      e.stopPropagation();
      this.openRental(control.dataset.open);
    }));
    this.querySelectorAll("[data-rank-control]").forEach((control) => {
      control.addEventListener("click", (e) => e.stopPropagation());
      control.addEventListener("mousedown", (e) => e.stopPropagation());
      control.addEventListener("keydown", (e) => e.stopPropagation());
    });
    this.querySelectorAll("[data-rank]").forEach((select) => {
      select.addEventListener("click", (e) => e.stopPropagation());
      select.addEventListener("change", async (e) => {
        e.stopPropagation();
        await this.setRank(select.dataset.rank, select.value);
      });
    });
    this.querySelectorAll("img.listing-photo").forEach((img) => img.addEventListener("error", () => img.remove()));
    this.querySelectorAll("img.floor-plan-image").forEach((img) => {
      const sync = () => {
        this.layoutFloorPlanBlobs();
        this.applyFloorPlanView();
      };
      img.addEventListener("load", sync);
      if (img.complete && img.naturalWidth) sync();
      img.addEventListener("error", () => {
        img.replaceWith(Object.assign(document.createElement("p"), { className: "notice", textContent: "The floor plan image could not be loaded." }));
      });
    });
    this.querySelector("#process-all")?.addEventListener("click", () => this.startProcessAll());
    this.querySelectorAll("[data-board-layout]").forEach((btn) => btn.addEventListener("click", () => this.setBoardLayout(btn.dataset.boardLayout)));
    this.querySelectorAll("[data-status-filter]").forEach((btn) => btn.addEventListener("click", () => {
      this.state.statusFilter = btn.dataset.statusFilter;
      this.render();
    }));
    this.querySelectorAll("[data-matrix-mode]").forEach((btn) => btn.addEventListener("click", () => {
      this.state.matrixMode = btn.dataset.matrixMode;
      this.state.matrixFilterOpen = null;
      this.render();
    }));
    this.querySelector("[data-matrix-score-sort]")?.addEventListener("click", (e) => {
      e.stopPropagation();
      this.state.matrixScoreSort = nextMatrixScoreSort(this.state.matrixScoreSort);
      this.state.matrixFilterOpen = null;
      this.render();
    });
    this.querySelector("#matrix-clear-filters")?.addEventListener("click", () => {
      this.state.matrixMarkFilters = {};
      this.state.matrixFilterOpen = null;
      this.render();
    });
    this.querySelectorAll("[data-matrix-filter]").forEach((btn) => btn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      const key = btn.dataset.matrixFilter;
      this.state.matrixFilterOpen = this.state.matrixFilterOpen === key ? null : key;
      this.render();
    }));
    this.querySelectorAll("[data-matrix-filter-menu]").forEach((menu) => {
      menu.addEventListener("click", (e) => e.stopPropagation());
      menu.addEventListener("pointerdown", (e) => e.stopPropagation());
    });
    this.querySelectorAll("[data-matrix-mark]").forEach((input) => input.addEventListener("change", () => {
      this.setMatrixMarkFilter(input.dataset.matrixMark, input.dataset.status, input.checked);
    }));
    this.querySelectorAll(".matrix-table [data-open]").forEach((row) => {
      row.addEventListener("click", () => this.openRental(row.dataset.open));
      row.addEventListener("keydown", (e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          this.openRental(row.dataset.open);
        }
      });
    });
    this.querySelector("#process-dialog-close")?.addEventListener("click", () => this.closeProcessDialog());
    this.querySelector("#process-overlay")?.addEventListener("click", (e) => {
      if (e.target.id === "process-overlay") this.closeProcessDialog();
    });
    this.querySelector("#add-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      if (this.pendingBusy()) return;
      this.state.busy = true;
      await this.withPending("add", "Reading listing", async () => {
        const detail = await api.create(fd.get("url"), fd.get("pastedText"));
        this.state.selectedId = detail.rental.id;
        this.state.detail = detail;
        this.state.dossierDraft = cloneDossierDraft(detail);
        this.state.openDossierSections = [];
        await this.refresh();
        this.state.view = "dossier";
      });
      this.state.busy = false;
      this.render();
    });
    this.querySelector("#paste-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (!this.confirmLeaveDossier()) return;
      const text = new FormData(e.target).get("pastedText");
      await this.withPending("paste", "Extracting listing", async () => {
        this.state.detail = await api.paste(this.state.selectedId, text);
        this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
        await this.refresh();
      });
    });
    this.querySelector("#delete-listing")?.addEventListener("click", async () => {
      const rental = this.state.detail?.rental;
      if (!rental || this.pendingBusy()) return;
      const label = rental.address || rental.listingTitle || "this listing";
      if (!window.confirm(`Delete ${label}? This cannot be undone.`)) return;
      await this.withPending("delete-listing", "Deleting listing", async () => {
        await api.deleteRental(rental.id);
        this.state.selectedId = null;
        this.state.detail = null;
        this.state.dossierDraft = null;
        this.state.view = "board";
        await this.refresh();
      });
    });
    this.querySelector("#process-one")?.addEventListener("click", async () => {
      this.captureDossierDraft();
      if (this.isDossierDirty()) await this.saveDossier();
      if (this.isDossierDirty()) return;
      await this.withPending("process-one", "Scoring apartment", async () => {
        this.state.detail = await api.processOne(this.state.selectedId);
        this.state.dossierDraft = this.adoptDossierDraft(this.state.detail);
        await this.refresh();
      });
    });
    this.querySelectorAll("[data-key]").forEach((btn) => btn.addEventListener("click", () => {
      if (!this.state.dossierDraft || this.pendingBusy()) return;
      this.captureDossierDraft();
      const item = (this.state.dossierDraft.checklist || []).find((entry) => entry.key === btn.dataset.key);
      if (!item) return;
      item.status = btn.dataset.status;
      item.source = "inspection";
      this.render();
    }));
    this.querySelector("#save-dossier")?.addEventListener("click", () => this.saveDossier());
    this.bindFloorPlan();
    this.querySelectorAll("[data-metric-choice]").forEach((btn) => btn.addEventListener("click", () => {
      if (!this.state.dossierDraft || this.pendingBusy()) return;
      this.captureDossierDraft();
      const metric = (this.state.dossierDraft.metrics || []).find((entry) => entry.key === btn.dataset.metricChoice);
      if (!metric) return;
      metric.value = metric.value === btn.dataset.value ? "" : btn.dataset.value;
      this.render();
    }));
    this.querySelectorAll("[data-metric]").forEach((input) => input.addEventListener("input", () => {
      const metric = (this.state.dossierDraft?.metrics || []).find((entry) => entry.key === input.dataset.metric);
      if (metric) metric.value = input.value;
      this.syncSaveButton();
    }));
    this.querySelector("#inspection-date")?.addEventListener("input", (e) => {
      if (this.state.dossierDraft) this.state.dossierDraft.inspectionDate = e.target.value;
      this.syncSaveButton();
    });
    this.querySelector("#notes")?.addEventListener("input", (e) => {
      if (this.state.dossierDraft) this.state.dossierDraft.notes = e.target.value;
      this.syncSaveButton();
    });
    this.querySelectorAll("[data-inspection-status]").forEach((btn) => btn.addEventListener("click", () => this.setInspectionStatus(btn.dataset.inspectionStatus)));
    this.querySelectorAll("details.dossier-card").forEach((card) => {
      const id = card.dataset.section;
      card.open = this.isDossierSectionOpen(id);
      card.addEventListener("toggle", () => {
        const open = (this.state.openDossierSections || []).filter((sectionId) => sectionId !== id);
        if (card.open) open.push(id);
        this.state.openDossierSections = open;
        if (id === "floor-plan" && card.open) {
          this.layoutFloorPlanBlobs();
          this.applyFloorPlanView();
        }
      });
    });
    this.querySelectorAll("[data-compare]").forEach((btn) => btn.addEventListener("click", () => {
      const id = btn.dataset.compare;
      this.state.compareIds = this.state.compareIds.includes(id) ? this.state.compareIds.filter((x) => x !== id) : [...this.state.compareIds, id];
      this.render();
    }));
    this.querySelector("#chat-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (this.pendingBusy()) return;
      const message = new FormData(e.target).get("message");
      this.state.chatMessages.push({ role: "user", content: message });
      this.state.chatDraft = "";
      await this.withPending("chat", "Sending", async () => {
        const res = await fetch("/api/chat", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ message, rentalIds: this.state.compareIds }),
        });
        if (!res.ok) {
          const text = await res.text();
          let error = "Request failed";
          try {
            error = JSON.parse(text).error || error;
          } catch {}
          throw new Error(error);
        }
        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let assistant = { role: "assistant", content: "" };
        this.state.chatMessages.push(assistant);
        let buffer = "";
        while (true) {
          const { value, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const parts = buffer.split("\n");
          buffer = parts.pop() || "";
          for (const line of parts) {
            if (!line.startsWith("data: ")) continue;
            try {
              const payload = JSON.parse(line.slice(6));
              if (payload.delta) assistant.content += payload.delta;
            } catch {}
          }
          this.render();
        }
        await this.refresh();
        this.state.view = "chat";
      });
    });
  }
}

function escapeHTML(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

customElements.define("hr-app", HrApp);
