---
title: "AI Chat and Search Features"
slug: "ai-chat-search"
category: "features"
order: 6
description: "Learn how to use AI-powered search and chat to find answers quickly"
---

# AI Chat and Search Features

Customer360 includes intelligent AI features that help you find answers quickly without browsing through pages of documentation. You can search using natural language questions, or chat directly with an AI assistant that synthesizes answers from the documentation.

## AI Search vs. AI Chat: What's the Difference?

It's helpful to understand when to use each feature:

| Feature | Best For | What It Does |
|---------|----------|--------------|
| **AI Search** | Finding specific documentation | Searches through all docs and shows you the most relevant articles and sections |
| **AI Chat** | Getting direct answers | Synthesizes an answer based on documentation and shows you exactly where the information came from |

**Think of it this way:** Search is like using a library catalog to find the right book. Chat is like asking a librarian who reads the books for you and gives you a direct answer with page references.

Both features use the same documentation source, so you'll always get accurate, up-to-date information.

## Using AI Search

The AI-powered search bar lets you ask questions in plain English—no special search syntax or keywords needed.

### How to Search

1. Click in the search bar at the top of any documentation page
2. Type your question naturally, just like you'd ask a colleague
3. Press Enter or click the search icon
4. Review the results and click any result to jump directly to that section

### Example Search Queries

- "How is sentiment score calculated?"
- "What does risk level mean?"
- "How do I create a saved view?"
- "Why is my account showing as at risk?"
- "Configure field mappings for Salesforce"

### Interpreting Search Results

Search results are ranked by relevance—how well each result matches the meaning of your question. Each result shows:

- **Document title** – The name of the article
- **Section heading** – The specific section within the article
- **Snippet** – A preview of the matching content
- **Relevance indicator** – How closely the result matches your query

Results are deduplicated, so you won't see the same article listed multiple times even if it has several matching sections.

### Tips for Better Search Results

- **Be specific** – "How to configure Salesforce field mappings" works better than "configuring"
- **Use natural language** – Ask questions like you would verbally, not as keyword fragments
- **Include context** – Mention what feature or area you're asking about
- **Try rephrasing** – If results aren't helpful, restate your question differently

## Using AI Chat

The AI Copilot panel is your intelligent assistant that can answer questions, explain concepts, and guide you to the right documentation.

### Accessing the Copilot Panel

The Copilot panel appears on the right side of every documentation page. On desktop, it's always visible. On mobile, tap the floating chat icon in the bottom-right corner to open it.

### Asking Questions

1. Type your question in the input box at the bottom of the Copilot panel
2. Press Enter to send (or Shift+Enter for a new line)
3. The AI will respond with an answer synthesized from the documentation

### Follow-Up Questions

The Copilot remembers your conversation context, so you can ask follow-up questions:

- **You:** "What is sentiment analysis?"
- **AI:** *[Explains sentiment analysis]*"*
- **You:** "What factors affect the score?"
- **AI:** *[Explains the factors that influence sentiment]*"*

This conversational approach lets you drill down into topics naturally.

### Understanding Citations

Every AI response includes **citations** that show you exactly where the information came from. Citations appear below the answer as numbered links like:

> **[1]** Understanding Sentiment Analysis
> **[2]** Risk Scoring Methodology

Clicking a citation takes you directly to that section in the documentation. This transparency lets you:

- **Verify the information** – See the source for yourself
- **Learn more** – Dive deeper into the topic
- **Build trust** – Know that answers are based on actual documentation

### Why Citations Matter

Unlike generic AI assistants that can "hallucinate" information, Customer360's AI only answers from your organization's documentation. Citations prove that every answer is grounded in verified content.

## Example Conversations

Here are some example conversations to illustrate how you can use AI Chat:

### Example 1: Understanding a Feature

**You:** What does the sentiment score actually mean?

**AI:** The sentiment score indicates customer satisfaction based on communications analysis. It ranges from -100 (very negative) to +100 (very positive), with recent interactions weighted more heavily.

**[1]** Understanding Sentiment Analysis

**You:** Why would an account suddenly have a negative score?

**AI:** A sudden negative shift usually indicates multiple recent support complaints, negative language in communications, or a series of unresolved tickets. The score is weighted toward recent interactions, so a pattern of negative activity in the past week can significantly impact the overall score.

**[1]** Understanding Sentiment Analysis

### Example 2: Step-by-Step Guidance

**You:** How do I create a saved view for at-risk accounts?

**AI:** To create a saved view for at-risk accounts:

1. Go to the Accounts page
2. Apply filters: set Risk Level to "Warning" or "Critical"
3. Click "Save View" and give it a name like "At-Risk Accounts"
4. The view will appear in your sidebar for quick access

**[1]** Saved Views and Data Tables

### Example 3: Troubleshooting

**You:** A field mapping isn't syncing from Salesforce. What should I check?

**AI:** If a field mapping isn't syncing, check:

1. The sync direction is set correctly (Salesforce to C360)
2. The "searchable" option is enabled if you want to filter by this field
3. The sync status shows no errors (check Admin > Sync Status)

**[1]** Configuring Field Mappings
**[2]** Sync Status Monitoring

## Tips and Troubleshooting

### Getting Better AI Responses

- **Ask complete questions** – "How do I configure field mappings?" is better than "field mappings"
- **Include context** – Mention what you're trying to accomplish
- **Be patient with complex queries** – Detailed questions may take a few seconds longer
- **Use follow-ups** – If the first answer isn't quite right, ask for clarification

### When AI Doesn't Return Useful Results

Sometimes the AI might not find exactly what you need. Here's what to try:

1. **Rephrase your question** – Try different words or describe it differently
2. **Use the search bar** – Search might surface relevant articles that browsing can show you
3. **Browse the sidebar navigation** – Sometimes scanning the categories helps you find the right section
4. **Check related articles** – At the bottom of each article, you'll find suggestions for related content

### Understanding Limitations

- The AI only knows what's in the documentation—it can't access real-time account data or perform actions
- Very recent changes to the platform might not be reflected immediately
- Complex multi-step questions work best when broken into smaller parts

### Privacy and Data

Your conversations with the AI Copilot are not stored persistently. When you refresh the page or navigate away, the chat history resets. No personal account data is shared with the AI—it only accesses the documentation content.

---

**Still have questions?** Try asking the Copilot panel on this page, or browse the related articles below for more information.
