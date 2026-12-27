import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";

import type { ExceptionDetail } from "@/api/client";
import { formatDateTime } from "@/lib/format/date";
import { fontFamilies } from "@/theme/tokens";

function JsonBlock({ value }: { value: unknown }) {
  const empty =
    value === null ||
    value === undefined ||
    (typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === 0);
  return (
    <Box
      component="pre"
      sx={{
        m: 0,
        p: 1.5,
        backgroundColor: "background.default",
        border: "1px solid",
        borderColor: "divider",
        borderRadius: 1,
        overflowX: "auto",
        fontFamily: fontFamilies.mono,
        fontSize: "0.875rem",
        lineHeight: 1.55,
        whiteSpace: "pre-wrap",
        wordBreak: "break-word",
      }}
    >
      {empty ? "-" : JSON.stringify(value, null, 2)}
    </Box>
  );
}

function MetaLine({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <Box sx={{ display: "flex", gap: 1, alignItems: "baseline", flexWrap: "wrap" }}>
      <Typography variant="caption" color="text.secondary" sx={{ minWidth: 92 }}>
        {label}
      </Typography>
      <Typography component="span" sx={{ fontSize: "0.9375rem", wordBreak: "break-word" }}>
        {value}
      </Typography>
    </Box>
  );
}

export function ExceptionEvidenceHistory({ detail }: { detail: ExceptionDetail }) {
  return (
    <Box
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "1fr", lg: "minmax(0, 1fr) minmax(0, 1fr)" },
        gap: 3,
        alignItems: "start",
      }}
    >
      <Paper component="section" aria-label="Evidence dan resolusi" sx={{ p: 2.5 }}>
        <Typography variant="h3" component="h2">
          Evidence
        </Typography>
        <Box sx={{ mt: 1.5 }}>
          <JsonBlock value={detail.evidence} />
        </Box>

        {detail.resolution_type ? (
          <Box sx={{ mt: 2.5, pt: 2, borderTop: "1px solid", borderColor: "divider" }}>
            <Typography variant="h4" component="h3" sx={{ mb: 1 }}>
              Resolusi tercatat
            </Typography>
            <Box sx={{ display: "flex", flexDirection: "column", gap: 0.75 }}>
              <MetaLine label="Resolution" value={detail.resolution_type} />
              <MetaLine label="Reason code" value={detail.resolution_reason_code ?? "-"} />
              <MetaLine label="Catatan" value={detail.resolution_note ?? "-"} />
              <MetaLine label="Resolved" value={formatDateTime(detail.resolved_at)} />
              <MetaLine label="Closed" value={formatDateTime(detail.closed_at)} />
            </Box>
            {detail.resolution_evidence ? (
              <Box sx={{ mt: 1.5 }}>
                <Typography variant="caption" color="text.secondary" sx={{ display: "block", mb: 0.75 }}>
                  Resolution evidence
                </Typography>
                <JsonBlock value={detail.resolution_evidence} />
              </Box>
            ) : null}
          </Box>
        ) : (
          <Typography variant="body2" color="text.secondary" sx={{ mt: 2 }}>
            Belum ada resolusi tercatat.
          </Typography>
        )}
      </Paper>

      <Paper component="section" aria-label="Riwayat dan audit" sx={{ p: 2.5 }}>
        <Typography variant="h3" component="h2">
          Riwayat
        </Typography>

        {detail.actions.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1.5 }}>
            Belum ada aksi pada exception ini.
          </Typography>
        ) : (
          <Box sx={{ mt: 1.25 }}>
            {detail.actions.map((action) => (
              <Box
                key={action.id}
                sx={{
                  py: 1.25,
                  borderBottom: "1px solid",
                  borderColor: "divider",
                  "&:last-of-type": { borderBottom: 0 },
                }}
              >
                <Box sx={{ display: "flex", justifyContent: "space-between", gap: 1.5 }}>
                  <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600 }}>
                    {action.action}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" noWrap>
                    {formatDateTime(action.created_at)}
                  </Typography>
                </Box>
                <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.25 }}>
                  {action.actor_type}
                  {action.actor_id ? ` · ${action.actor_id.slice(0, 8)}...` : ""}
                </Typography>
                {action.note ? (
                  <Typography variant="body2" sx={{ mt: 0.5 }}>
                    {action.note}
                  </Typography>
                ) : null}
              </Box>
            ))}
          </Box>
        )}

        <Box sx={{ mt: 2.5, pt: 2, borderTop: "1px solid", borderColor: "divider" }}>
          <Typography variant="h4" component="h3" sx={{ mb: 1 }}>
            Audit terkait
          </Typography>
          {detail.audit.length === 0 ? (
            <Typography variant="body2" color="text.secondary">
              Belum ada audit event terkait.
            </Typography>
          ) : (
            detail.audit.slice(0, 10).map((event) => (
              <Box
                key={event.id}
                sx={{
                  py: 1,
                  borderBottom: "1px solid",
                  borderColor: "divider",
                  "&:last-of-type": { borderBottom: 0 },
                }}
              >
                <Box sx={{ display: "flex", justifyContent: "space-between", gap: 1.5 }}>
                  <Typography
                    sx={{ fontFamily: fontFamilies.mono, fontSize: "0.875rem", fontWeight: 600 }}
                  >
                    {event.action}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" noWrap>
                    {formatDateTime(event.created_at)}
                  </Typography>
                </Box>
                <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.25 }}>
                  {event.entity_type}
                  {event.reason ? ` · ${event.reason}` : ""}
                </Typography>
              </Box>
            ))
          )}
        </Box>
      </Paper>
    </Box>
  );
}
