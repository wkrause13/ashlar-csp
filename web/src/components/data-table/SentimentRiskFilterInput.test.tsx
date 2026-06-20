import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { SentimentRiskFilterInput } from './SentimentRiskFilterInput';

describe('SentimentRiskFilterInput', () => {
  it('renders correctly with default risk subtype', () => {
    const onChange = vi.fn();
    const condition = { subType: 'risk', timeRange: 90 };
    
    render(
      <SentimentRiskFilterInput 
        value="critical" 
        onChange={onChange} 
        condition={condition} 
      />
    );
    
    expect(screen.getByText('Risk Category')).toBeDefined();
    expect(screen.getByText('Last 90 days')).toBeDefined();
  });

  it('renders correctly with trend subtype', () => {
    const onChange = vi.fn();
    const condition = { subType: 'trend', timeRange: 30 };
    
    render(
      <SentimentRiskFilterInput 
        value="improving" 
        onChange={onChange} 
        condition={condition} 
      />
    );
    
    expect(screen.getByText('Trend Category')).toBeDefined();
    expect(screen.getByText('Last 30 days')).toBeDefined();
  });
});
