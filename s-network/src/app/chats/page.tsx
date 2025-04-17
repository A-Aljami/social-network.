"use client";

import React, { useEffect, useState, useCallback, useRef } from "react";
import EmojiPicker from 'emoji-picker-react';

interface ChatMessage {
  id?: string | number;
  message: string;
  type: string;
  sender?: string;
  sender_name?: string;
  sender_id?: number;
  sent_at?: string;
  timestamp?: Date;
  isSystem?: boolean;
  data?: Array<{
    id: string | number;
    message: string;
    sender_name: string;
    sender_id: number;
    sent_at: string;
  }>;
}

export default function Chats() {
  const [wsStatus, setWsStatus] = useState<string>("Connecting...");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [inputMessage, setInputMessage] = useState<string>("");
  const [username, setUsername] = useState<string>("");
  const [isTyping, setIsTyping] = useState<boolean>(false);
  const [typingUsers, setTypingUsers] = useState<Set<string>>(new Set());
  const [showEmojiPicker, setShowEmojiPicker] = useState<boolean>(false);

  const wsRef = useRef<WebSocket | null>(null);
  const reconnectTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  const heartbeatIntervalRef = useRef<NodeJS.Timeout | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const connectingRef = useRef<boolean>(false);
  const typingTimeoutRef = useRef<NodeJS.Timeout | null>(null);

  // Scroll to bottom of messages
  const scrollToBottom = () => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  };

  // Effect to scroll down whenever messages change
  useEffect(() => {
    scrollToBottom();
  }, [messages]);

  // Safely add a message to the state to prevent race conditions
  const addMessage = useCallback((newMessage: ChatMessage) => {
    setMessages(prevMessages => {
      // For history messages, we need to convert them to our format
      if (newMessage.type === "history" && Array.isArray(newMessage.data)) {
        const historyMessages = newMessage.data.map(msg => ({
          id: msg.id,
          message: msg.message,
          type: "message",
          sender: msg.sender_name,
          sender_id: msg.sender_id,
          timestamp: new Date(msg.sent_at),
          isSystem: false
        }));
        return [...historyMessages.reverse(), ...prevMessages];
      }
      
      return [...prevMessages, newMessage];
    });
  }, []);

  // Helper function to add system messages
  const addSystemMessage = useCallback((content: string) => {
    addMessage({
      message: content, 
      type: "system",
      timestamp: new Date(),
      isSystem: true
    });
  }, [addMessage]);

  // Function to establish WebSocket connection
  const connectWebSocket = useCallback(() => {
    // Prevent multiple connection attempts
    if (connectingRef.current) return;
    connectingRef.current = true;

    // Clear any existing connection
    if (wsRef.current) {
      try {
        wsRef.current.close();
      } catch (e) {
        console.error("Error closing existing connection:", e);
      }
      wsRef.current = null;
    }

    // Clear any existing timeouts/intervals
    if (reconnectTimeoutRef.current) {
      clearTimeout(reconnectTimeoutRef.current);
      reconnectTimeoutRef.current = null;
    }
    
    if (heartbeatIntervalRef.current) {
      clearInterval(heartbeatIntervalRef.current);
      heartbeatIntervalRef.current = null;
    }

    setWsStatus("Connecting...");
    addSystemMessage("Attempting WebSocket connection...");
    
    try {
      // Create new WebSocket connection
      const ws = new WebSocket("ws://localhost:8080/ws/chat");
      wsRef.current = ws;
      
      // Connection established
      ws.onopen = () => {
        connectingRef.current = false;
        setWsStatus("Connected");
        addSystemMessage("WebSocket connection established!");
        
        // Set up heartbeat to keep connection alive
        heartbeatIntervalRef.current = setInterval(() => {
          if (ws.readyState === WebSocket.OPEN) {
            try {
              ws.send(JSON.stringify({ 
                type: "heartbeat",
                message: "Keep alive",
                timestamp: new Date()
              }));
            } catch (e) {
              console.error("Error sending heartbeat:", e);
              if (ws === wsRef.current) {
                connectWebSocket();
              }
            }
          }
        }, 30000);
      };
      
      // Handle incoming messages
      ws.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data);
          
          // Don't show heartbeat responses
          if (data.type === "heartbeat") return;

          switch (data.type) {
            case "welcome":
            case "join":
            case "leave":
              addSystemMessage(data.message);
              break;

            case "history":
              addMessage(data);
              break;

            case "message":
              addMessage({
                id: data.id,
                message: data.message,
                type: data.type,
                sender: data.sender,
                sender_id: data.senderId,
                timestamp: new Date(data.time)
              });
              break;

            case "typing":
              if (data.sender !== username) {
                setTypingUsers(prev => {
                  const newSet = new Set(prev);
                  newSet.add(data.sender);
                  // Remove user after 3 seconds of no updates
                  setTimeout(() => {
                    setTypingUsers(prev => {
                      const newSet = new Set(prev);
                      newSet.delete(data.sender);
                      return newSet;
                    });
                  }, 3000);
                  return newSet;
                });
              }
              break;

            default:
              console.log("Received unknown message type:", data);
          }
        } catch (e) {
          console.error("Error parsing message:", e);
          addSystemMessage(`Received: ${event.data}`);
        }
      };
      
      // Handle errors
      ws.onerror = (error) => {
        console.error("WebSocket error:", error);
        setWsStatus("Error occurred");
        addSystemMessage("WebSocket error occurred");
        connectingRef.current = false;
      };
      
      // Handle connection closure
      ws.onclose = (event) => {
        setWsStatus("Disconnected");
        addSystemMessage(`WebSocket connection closed: ${event.reason || "No reason provided"}`);
        connectingRef.current = false;
        
        if (heartbeatIntervalRef.current) {
          clearInterval(heartbeatIntervalRef.current);
          heartbeatIntervalRef.current = null;
        }
        
        // Set up reconnection with exponential backoff
        const delay = Math.min(5000, 1000 * Math.pow(1.5, 1));
        addSystemMessage(`Reconnecting in ${delay/1000} seconds...`);
        
        reconnectTimeoutRef.current = setTimeout(() => {
          connectWebSocket();
        }, delay);
      };
    } catch (error) {
      console.error("Failed to create WebSocket:", error);
      setWsStatus("Failed to connect");
      addSystemMessage("Failed to create WebSocket connection");
      connectingRef.current = false;
      
      reconnectTimeoutRef.current = setTimeout(() => {
        connectWebSocket();
      }, 5000);
    }
  }, [username, addSystemMessage, addMessage]);

  // Connect on component mount
  useEffect(() => {
    // Get username from localStorage or API
    fetch("/api/profile")
      .then(res => res.json())
      .then(data => {
        const displayName = data.nickname || `${data.first_name} ${data.last_name}`;
        setUsername(displayName);
      })
      .catch(console.error);

    connectWebSocket();
    
    return () => {
      if (wsRef.current) {
        try {
          wsRef.current.close();
        } catch (e) {
          console.error("Error closing WebSocket:", e);
        }
        wsRef.current = null;
      }
      
      if (reconnectTimeoutRef.current) {
        clearTimeout(reconnectTimeoutRef.current);
      }
      
      if (heartbeatIntervalRef.current) {
        clearInterval(heartbeatIntervalRef.current);
      }

      if (typingTimeoutRef.current) {
        clearTimeout(typingTimeoutRef.current);
      }
    };
  }, [connectWebSocket]);

  // Handle manual reconnection
  const handleReconnect = useCallback(() => {
    addSystemMessage("Manual reconnection initiated");
    connectWebSocket();
  }, [connectWebSocket, addSystemMessage]);

  // Handle sending a message
  const sendMessage = useCallback(() => {
    if (!inputMessage.trim() || !wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
      return;
    }
    
    try {
      wsRef.current.send(JSON.stringify({
        type: "message",
        message: inputMessage.trim()
      }));
      setInputMessage("");
      setIsTyping(false);
    } catch (error) {
      console.error("Error sending message:", error);
      addSystemMessage("Failed to send message. Connection may be lost.");
      
      if (wsRef.current) {
        const ws = wsRef.current;
        setTimeout(() => {
          if (ws === wsRef.current) {
            connectWebSocket();
          }
        }, 1000);
      }
    }
  }, [inputMessage, connectWebSocket, addSystemMessage]);

  // Handle input changes and typing status
  const handleInputChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    setInputMessage(e.target.value);
    
    // Handle typing status
    if (!isTyping && e.target.value.trim() !== "") {
      setIsTyping(true);
      try {
        wsRef.current?.send(JSON.stringify({
          type: "typing",
          message: "is typing..."
        }));
      } catch (e) {
        console.error("Error sending typing status:", e);
      }
    }

    // Clear existing timeout
    if (typingTimeoutRef.current) {
      clearTimeout(typingTimeoutRef.current);
    }

    // Set new timeout to clear typing status
    typingTimeoutRef.current = setTimeout(() => {
      setIsTyping(false);
    }, 3000);
  };

  // Handle emoji click
  const handleEmojiClick = (emoji: any) => {
    setInputMessage(prev => prev + emoji.emoji);
    setShowEmojiPicker(false);
  };

  // Handle input key press (send on Enter)
  const handleKeyPress = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      sendMessage();
    }
  };

  return (
    <div className="min-h-screen bg-gradient-to-br from-gray-50 to-gray-100 p-4">
      <div className="max-w-4xl mx-auto">
        <div className="bg-white rounded-2xl shadow-xl overflow-hidden border border-gray-100">
          {/* Header */}
          <div className="p-4 bg-white border-b border-gray-100 flex items-center justify-between sticky top-0 z-10">
            <h1 className="text-2xl font-semibold text-gray-800">Public Chat</h1>
            <div className="flex items-center gap-4">
              <div className={`px-3 py-1.5 rounded-full text-sm font-medium flex items-center gap-2 ${
                wsStatus === "Connected" 
                  ? "bg-green-50 text-green-700 border border-green-200" 
                  : wsStatus === "Connecting..." 
                    ? "bg-yellow-50 text-yellow-700 border border-yellow-200" 
                    : "bg-red-50 text-red-700 border border-red-200"
              }`}>
                {wsStatus === "Connected" && (
                  <span className="w-2 h-2 rounded-full bg-green-500 animate-pulse"></span>
                )}
                {wsStatus === "Connecting..." && (
                  <span className="w-2 h-2 rounded-full bg-yellow-500 animate-pulse"></span>
                )}
                {wsStatus === "Disconnected" && (
                  <span className="w-2 h-2 rounded-full bg-red-500"></span>
                )}
                {wsStatus}
              </div>
              <button 
                onClick={handleReconnect}
                className="px-4 py-1.5 bg-blue-600 text-white text-sm font-medium rounded-full hover:bg-blue-700 transition-colors focus:outline-none focus:ring-2 focus:ring-blue-500 focus:ring-offset-2"
              >
                Reconnect
              </button>
            </div>
          </div>
          
          {username && (
            <div className="px-4 py-2 bg-black-50 border-b border-black-100">
              <div className="text-sm text-black-600">
                Chatting as <span className="font-semibold text-black-900">{username}</span>
              </div>
            </div>
          )}
          
          {/* Messages */}
          <div className="h-[calc(100vh-280px)] overflow-y-auto p-4 bg-black-50">
            {messages.length === 0 ? (
              <div className="flex flex-col items-center justify-center h-full text-black-500">
                <svg className="w-12 h-12 mb-2 text-gray-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                </svg>
                <p className="text-center font-medium">No messages yet</p>
                <p className="text-sm">Start the conversation!</p>
              </div>
            ) : (
              <div className="space-y-3">
                {messages.map((msg, index) => (
                  <div 
                    key={index} 
                    className={`animate-fadeIn ${
                      msg.isSystem
                        ? "flex justify-center" 
                        : "flex flex-col"
                    }`}
                  >
                    {msg.isSystem ? (
                      <div className="inline-block bg-gray-100 text-gray-600 text-sm px-3 py-1 rounded-full">
                        {msg.message}
                      </div>
                    ) : (
                      <div className={`max-w-[80%] ${msg.sender === username ? "self-end" : "self-start"}`}>
                        <div className={`flex flex-col ${msg.sender === username ? "items-end" : "items-start"}`}>
                          <div className={`px-4 py-2 rounded-2xl break-words ${
                            msg.sender === username
                              ? "bg-blue-600 text-white" 
                              : "bg-white border border-gray-200"
                          }`}>
                            {!msg.isSystem && msg.sender !== username && (
                              <div className="font-medium text-sm mb-1">
                                {msg.sender}
                              </div>
                            )}
                            <div className="whitespace-pre-wrap">{msg.message}</div>
                          </div>
                          <div className="text-xs text-gray-500 mt-1 px-1">
                            {msg.timestamp ? new Date(msg.timestamp).toLocaleTimeString([], {
                              hour: '2-digit',
                              minute: '2-digit'
                            }) : ''}
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
                <div ref={messagesEndRef} />
              </div>
            )}
          </div>
          
          {/* Typing indicator */}
          {typingUsers.size > 0 && (
            <div className="px-4 py-2 bg-gray-50 border-t border-gray-100">
              <div className="flex items-center gap-2 text-sm text-gray-600">
                <div className="flex gap-1">
                  <span className="animate-bounce">•</span>
                  <span className="animate-bounce delay-100">•</span>
                  <span className="animate-bounce delay-200">•</span>
                </div>
                {Array.from(typingUsers).join(", ")} {typingUsers.size === 1 ? "is" : "are"} typing...
              </div>
            </div>
          )}
          
          {/* Message input */}
          <div className="p-4 border-t border-gray-100 bg-white">
            <div className="flex gap-2">
              <div className="flex-grow relative">
                <textarea
                  value={inputMessage}
                  onChange={handleInputChange}
                  onKeyPress={handleKeyPress}
                  placeholder="Type a message..."
                  className="w-full px-4 py-3 rounded-xl bg-gray-50 border border-gray-200 focus:border-blue-500 focus:ring-2 focus:ring-blue-100 transition-all resize-none"
                  rows={1}
                  style={{ minHeight: '44px', maxHeight: '120px' }}
                />
                <button
                  onClick={() => setShowEmojiPicker(!showEmojiPicker)}
                  className="absolute right-3 bottom-3 text-gray-500 hover:text-gray-700 transition-colors"
                >
                  <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" strokeWidth={1.5} stroke="currentColor" className="w-6 h-6">
                    <path strokeLinecap="round" strokeLinejoin="round" d="M15.182 15.182a4.5 4.5 0 01-6.364 0M21 12a9 9 0 11-18 0 9 9 0 0118 0zM9.75 9.75c0 .414-.168.75-.375.75S9 10.164 9 9.75 9.168 9 9.375 9s.375.336.375.75zm-.375 0h.008v.015h-.008V9.75zm5.625 0c0 .414-.168.75-.375.75s-.375-.336-.375-.75.168-.75.375-.75.375.336.375.75zm-.375 0h.008v.015h-.008V9.75z" />
                  </svg>
                </button>
                {showEmojiPicker && (
                  <div className="absolute bottom-full right-0 mb-2">
                    <div className="relative">
                      <EmojiPicker
                        onEmojiClick={handleEmojiClick}
                        width={320}
                        height={400}
                      />
                    </div>
                  </div>
                )}
              </div>
              <button
                onClick={sendMessage}
                disabled={!inputMessage.trim() || wsStatus !== "Connected"}
                className={`px-6 rounded-xl font-medium flex items-center justify-center min-w-[100px] ${
                  !inputMessage.trim() || wsStatus !== "Connected"
                    ? "bg-gray-100 text-gray-400 cursor-not-allowed"
                    : "bg-blue-600 text-white hover:bg-blue-700 transition-colors"
                }`}
              >
                Send
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
