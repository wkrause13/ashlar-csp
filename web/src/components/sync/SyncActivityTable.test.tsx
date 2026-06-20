import { render, screen } from '@testing-library/react';
import { SyncActivityTable } from './SyncActivityTable';
import { describe, it, expect } from 'vitest';

describe('SyncActivityTable', () => {
  it('renders table headers', () => {
    render(<SyncActivityTable logs={[]} />);
    expect(screen.getByText('Timestamp')).toBeInTheDocument();
    expect(screen.getByText('Action')).toBeInTheDocument();
  });

  it('renders empty state', () => {
    render(<SyncActivityTable logs={[]} />);
    expect(screen.getByText('No recent sync activity found')).toBeInTheDocument();
  });
});