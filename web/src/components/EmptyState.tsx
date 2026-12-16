interface EmptyStateProps {
  title: string;
  description: string;
  command?: string;
}

export function EmptyState({ title, description, command }: EmptyStateProps) {
  return (
    <div className="empty-state">
      <h2>{title}</h2>
      <p>{description}</p>
      {command && <code className="code-chip">{command}</code>}
    </div>
  );
}
