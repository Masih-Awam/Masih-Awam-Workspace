---
name: data-visualization-dashboards
description: Designs high-clarity dashboards, KPI strips, data tables, and charts using appropriate chart types, tabular numerals, and zero chart junk. Use when building analytics, admin consoles, ERP reports, or operational dashboards.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# Data Visualization & Dashboard Craft

Dashboards exist to support fast decisions, not to decorate a page with rainbow charts.

## 1. Choose the Right Chart for the Question

- **Time Series / Trends**: Line or subtle Area chart (time strictly on X-axis).
- **Category Comparison**: Vertical or horizontal Bar chart (use horizontal bars when category names are long).
- **Part-to-Whole (<= 5 categories)**: Stacked Bar or clean percentage breakdown; avoid crowded Donut/Pie charts with > 5 slices.
- **Never** use 3D charts, exploding pie wedges, or misleading dual Y-axes with mismatched scales.

## 2. KPI Card Hierarchy

Keep each KPI card scannable in under 2 seconds:
1. **Metric Label** (muted, concise, e.g., `"Total Stock Value"`).
2. **Primary Value** (`font-semibold tabular-nums`, clear unit/currency).
3. **Comparison Delta** (`Badge` showing `"+4.2% vs last month"` with semantic `success`/`destructive` tone).

Limit top KPI strips to **3–4 cards** (`grid-cols-1 sm:grid-cols-2 lg:grid-cols-4`).

## 3. Dense Data Tables (`DataTable`)

- Show **4–7 high-signal columns**; push secondary details into a row detail drawer or detail screen.
- Format numbers and dates consistently (`tabular-nums`, ISO or localized dates).
- Always provide search/filter placeholder text, meaningful empty state copy, and clear status `Badge`s.

## 4. Visual Restraint

- Use at most **1–3 harmonious chart series colors** tied to semantic tokens; reserve `destructive` strictly for negative anomalies or thresholds.
- Always label units (`IDR`, `kg`, `ms`, `%`) directly in headers or tooltips.
