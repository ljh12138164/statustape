import { useState } from "react";
import { Check, Copy } from "lucide-react";

interface Props {
  value: string;
  copyLabel: string;
  copiedLabel: string;
  umamiEvent?: "copy_mcp" | "copy_feed";
}

export function McpCopyBox({ value, copyLabel, copiedLabel, umamiEvent = "copy_mcp" }: Props) {
  const [copied, setCopied] = useState(false);

  const onCopy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignore
    }
  };

  return (
    <div className="st-code-box">
      <code>{value}</code>
      <button type="button" className="st-btn" onClick={onCopy} data-umami-event={umamiEvent}>
        {copied ? <Check size={13} /> : <Copy size={13} />}
        <span>{copied ? copiedLabel : copyLabel}</span>
      </button>
    </div>
  );
}
