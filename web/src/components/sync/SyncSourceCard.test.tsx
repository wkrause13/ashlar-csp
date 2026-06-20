import { render, screen } from '@testing-library/react';
import { SyncSourceCard } from './SyncSourceCard';
import { describe, it, expect } from 'vitest';
import type { SyncCursor } from "@/api/types";

describe('SyncSourceCard', () => {
  const mockCursor: SyncCursor = {
    objectName: "Account",
    status: "success",
    errorMessage: null,
    lastSyncAt: "2023-01-01T00:00:00Z",
    recordsSynced: 100,
    lastModifiedCursor: "2023-01-01T00:00:00Z"
  };

  it('renders object name', () => {
    render(<SyncSourceCard cursor={mockCursor} />);
    expect(screen.getByText('Account')).toBeInTheDocument();
  });

  it('renders status error message if present', () => {
    const errorCursor = { ...mockCursor, status: "failed", errorMessage: "Something went wrong" };
    render(<SyncSourceCard cursor={errorCursor} />);
    expect(screen.getByText('Something went wrong')).toBeInTheDocument();
  });
});
