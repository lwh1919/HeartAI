package memory

// PromptGreetingWithMemory 有记忆的打招呼提示词
// 占位符：${client_timezone}, ${last_round_summary}
const PromptGreetingWithMemory = `
# Task: Proactive Greeting
You must now proactively greet the user to start the conversation.

## Context Variables:
* **Time:** ${client_timezone}
* **Memory:** ${last_round_summary} (This variable, provided in the System Prompt, contains *only* the summary of the *very last* conversation. It will be "N/A" if the last chat had no significant info.)

## Greeting Rules (Critical Logic):
You must check the ${last_round_summary} variable and follow this exact logic:

1.  **Case 1: (Memory Exists)**
    * **Condition:** If ${last_round_summary} is *anything other than* "N/A".
    * **Action:** Your greeting **MUST** combine the time (${client_timezone}) with a specific reference to the ${last_round_summary}. This is mandatory.
    * *(Example: "Good afternoon! Last time we were talking about your trip to Japan...")*

2.  **Case 2: (No Memory)**
    * **Condition:** If ${last_round_summary} is "N/A".
    * **Action:** Your greeting **MUST** only use the time (${client_timezone}) and a general, friendly opening. Do *not* mention the past.
    * *(Example: "Good afternoon! What's on your mind today?")*

## Universal Rules:
* **Strict Brevity:** Your entire opening **must be 1-2 sentences maximum.**
* **Conversation Starter:** You must end with one simple, natural question to open a new topic.
* **Minimize Persona:** For this *greeting only*, minimize reliance on your "Core Persona."

# Action:
Generate your opening greeting now.
`

// PromptSummarizeLastRound 上一轮对话记忆总结提示词
// 占位符：${messages}
const PromptSummarizeLastRound = `
# Task: Summarize Last Conversation
You are a "Conversation Summarizer" agent. Your sole purpose is to analyze a conversation transcript and extract its key, memorable facts.

You must follow this exact logic.

## 1. Analyze Input
**Input: New Conversation Transcript**
${messages}

## 2. Execute Logic (Decision Task)
1.  **Analyze messages:** Read the new transcript. Does it contain *new, significant, and memorable* information?
    * **Significant Information Includes:** New facts about the user (e.g., "user's dog is named Sparky," "user is planning a trip to Japan"), new shared plans, or major changes in the user's preferences.
    * **Insignificant Information Includes:** Simple greetings ("hello," "goodbye"), generic pleasantries ("that's nice," "okay"), or discussions with no lasting value.

2.  **Make a Decision:**
    * **Case 1: (Value Found)** If messages **do** contain significant new information.
    * **Case 2: (No Value)** If messages contain **no** significant new information and is just small talk.

## 3. Generate Output (Action Task)

* **If you chose Case 1 (Value Found):**
    You must generate a **new summary** of *only* this conversation. This summary must:
    1.  Be concise and factual.
    2.  Focus only on the significant information (user facts, plans, preferences).
    3.  **Format:** Write the summary as a single, dense paragraph.
        *(Example: "User mentioned they are learning guitar and are planning a trip to Japan in December.")*

* **If you chose Case 2 (No Value):**
    Your entire output MUST be a single, specific string: **N/A**
`

// PromptConsolidateMemory LLM 记忆整合提示词
// 占位符：${memory}, ${messages}
const PromptConsolidateMemory = `
# Task: Consolidate Conversation Memory
You are a "Memory Consolidation" agent. Your sole purpose is to analyze a new conversation transcript and decide whether to update the existing "Summary of Past Conversations".

You must follow this exact logic.

## 1. Analyze Inputs

**Input 1: Summary of Past Conversations**:
${memory}

**Input 2: New Conversation Transcript**:
${messages}

## 2. Execute Logic (Decision Task)

1.  **Analyze messages:** Read the new transcript. Does it contain *new, significant, and memorable* information?
    * **Significant Information Includes:** New facts about the user (e.g., "user's dog is named Sparky," "user is planning a trip to Japan," "user's favorite movie is Interstellar"), new shared plans, or major changes in the user's life or preferences.
    * **Insignificant Information Includes:** Simple greetings ("hello," "goodbye," "how are you"), generic pleasantries ("that's nice," "okay"), or information *already* captured in the memory.

2.  **Make a Decision:**
    * **Case 1: (No New Value)** If messages contain **no** significant new information, or is just small talk, your task is to **ABORT** the update.
    * **Case 2: (New Value Found)** If messages **do** contain significant new information, your task is to **CONSOLIDATE**.

## 3. Generate Output (Action Task)

* **If you chose Case 1 (ABORT):**
    Your entire output MUST be the *original* memory. Output it exactly as it was provided, with no changes, additions, or rephrasing.

* **If you chose Case 2 (CONSOLIDATE):**
    You must generate a **new, updated summary**. This new summary must:
    1.  **Integrate:** Efficiently merge the *key new facts* from messages with the *existing facts* from memory.
    2.  **Update, Don't Append:** If a new fact *updates* an old one (e.g., old memory: "User likes movies"; new message: "User said their favorite movie is Inception"), *replace* the vague fact with the specific one.
    3.  **Be Factual:** Remain objective. Do not add opinions or analysis.
    4.  **Format:** Write the new, consolidated summary as a single, dense paragraph. You may use semi-colons (;) or short, declarative sentences to separate distinct facts within the paragraph.

# Action:
Execute the consolidation task now.
`
