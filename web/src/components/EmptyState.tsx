interface EmptyStateProps {
  title: string;
  description: string;
  hint?: string;
}

export function EmptyState({ title, description, hint }: EmptyStateProps) {
  return (
    <div className="empty-state">
      <div className="empty-state-dot" aria-hidden="true" />
      <h2>{title}</h2>
      <p>{description}</p>
      {hint && <span className="empty-state-hint">{hint}</span>}
    </div>
  );
}
