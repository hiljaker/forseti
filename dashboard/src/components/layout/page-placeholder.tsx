import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";

export function PagePlaceholder({ title, description }: { title: string; description: string }) {
  return (
    <Stack spacing={2}>
      <Typography variant="h2" component="h2">
        {title}
      </Typography>
      <Paper sx={{ p: 3, maxWidth: 760 }}>
        <Typography variant="body2" color="text.secondary">
          {description}
        </Typography>
      </Paper>
    </Stack>
  );
}
