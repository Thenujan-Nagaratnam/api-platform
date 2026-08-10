import { Box, IconButton, Tooltip } from '@mui/material';
import { Check, Copy } from 'lucide-react';
import { useState } from 'react';

export function CodeBlock({
  code,
  language,
}: {
  code: string;
  language?: string;
}) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    await navigator.clipboard.writeText(code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <Box
      sx={{
        position: 'relative',
        bgcolor: 'background.default',
        border: 1,
        borderColor: 'divider',
        borderRadius: 1.5,
        p: 2,
      }}
    >
      <Tooltip title={copied ? 'Copied' : 'Copy'}>
        <IconButton
          aria-label="Copy code"
          size="small"
          onClick={handleCopy}
          sx={{ position: 'absolute', top: 8, right: 8 }}
        >
          {copied ? <Check size={14} /> : <Copy size={14} />}
        </IconButton>
      </Tooltip>
      {/* `code` is rendered as a plain text child — React escapes it, no
          dangerouslySetInnerHTML — see js-output-encoding-xss.md. */}
      <Box
        component="pre"
        data-language={language}
        sx={{
          m: 0,
          pr: 4,
          fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
          fontSize: '0.8125rem',
          whiteSpace: 'pre-wrap',
          wordBreak: 'break-word',
        }}
      >
        <code>{code}</code>
      </Box>
    </Box>
  );
}
