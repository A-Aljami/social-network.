"use client";

import React, { useState, useEffect, useRef, useCallback } from "react";
import { useRouter } from "next/navigation";
import { Send, Loader2, Users, Globe, MessageSquare, X, Check, CheckCheck, Bell } from '../components/icons';

// Message interface
interface Message {
  content: string;
  sender: string;
  sender_id: number;
  timestamp: string;
}

// Private Message interface
interface PrivateMessage {
  id?: number;
  content: string;
  sender_id: number;
  recipient_id: number;
  sender_name?: string;
  timestamp: string;
  is_read?: boolean;
  type?: string; // Add type field for message type
}

// User interface
interface User {
  id: number;
  first_name: string;
  last_name: string;
  nickname?: string;
  email: string;
  has_messages?: boolean;
  last_message_time?: string;
  unread_count?: number;
}

export default function Chat() {
  // State variables
  const [messages, setMessages] = useState<Message[]>([]);
  const [privateMessages, setPrivateMessages] = useState<PrivateMessage[]>([]);
  const [newMessage, setNewMessage] = useState("");
  const [isConnected, setIsConnected] = useState(false);
  const [isPrivateConnected, setIsPrivateConnected] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [userId, setUserId] = useState<number | null>(null);
  const [userName, setUserName] = useState<string>("");
  const [error, setError] = useState<string | null>(null);
  const [activeChat, setActiveChat] = useState<"global" | "private">("global");
  const [selectedUser, setSelectedUser] = useState<User | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [showUsersList, setShowUsersList] = useState(true);
  const [typingUsers, setTypingUsers] = useState<{[key: number]: boolean}>({});
  const [isTyping, setIsTyping] = useState(false);
  const typingTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  const historyTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  // Add notification state
  const [unreadMessages, setUnreadMessages] = useState<{[key: number]: number}>({});
  const [notificationPermission, setNotificationPermission] = useState<NotificationPermission>("default");

  // Refs
  const wsRef = useRef<WebSocket | null>(null);
  const privateWsRef = useRef<WebSocket | null>(null);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);
  const router = useRouter();

  // Check authentication
  useEffect(() => {
    const checkAuth = async () => {
      try {
        const response = await fetch("http://localhost:8080/api/auth/check", {
          credentials: "include",
        });
        const data = await response.json();

        if (!data.authenticated) {
          router.push("/login");
          return;
        }

        setUserId(data.user_id);
        
        // Store first name for display if available
        if (data.first_name) {
          setUserName(data.first_name);
        }
        
        // Fetch chat history after successful authentication
        // fetchChatHistory();
      } catch (err) {
        console.error("Auth check error:", err);
        setError("Failed to check authentication status");
        setIsLoading(false);
      }
    };

    checkAuth();
  }, [router]);

  // Fetch chat history
  const fetchChatHistory = async () => {
    try {
      const response = await fetch("http://localhost:8080/api/chat/messages", {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`Error fetching chat history: ${response.status}`);
      }
      
      const data = await response.json();
      setMessages(data);
    } catch (err) {
      console.error("Error fetching chat history:", err);
      setError("Failed to load chat history");
      setIsLoading(false); // Only set to false on error
    }
  };

  // Fetch users list
  const fetchUsers = useCallback(async () => {
    try {
      // Only set loading state on initial fetch, not on refreshes
      if (users.length === 0) {
        setIsLoading(true);
      }
      setError(null); // Clear any previous errors
      
      console.log("Fetching users, current user ID:", userId);
      
      if (!userId) {
        console.error("Cannot fetch users: User ID is not set");
        setError("Authentication error. Please log in again.");
        setIsLoading(false);
        return;
      }
      
      const requestUrl = "http://localhost:8080/api/private-messages/users";
      console.log("Fetching from URL:", requestUrl);
      
      // Try to fetch from backend with cache-busting
      const response = await fetch(`${requestUrl}?_=${new Date().getTime()}`, {
        method: "GET",
        credentials: "include",
        headers: {
          'Accept': 'application/json',
          'Cache-Control': 'no-cache',
          'Pragma': 'no-cache'
        }
      });
      
      console.log("Response status:", response.status);
      
      if (!response.ok) {
        let errorMessage = "Unable to load users. Backend server may be unavailable.";
        try {
          const errorText = await response.text();
          console.error(`Error response (${response.status}):`, errorText);
          if (errorText) {
            // Try to parse as JSON
            try {
              const errorJson = JSON.parse(errorText);
              if (errorJson.error) {
                errorMessage = errorJson.error;
              }
            } catch (e) {
              // If not JSON, use the text directly if it's not too long
              if (errorText.length < 100) {
                errorMessage = `Server error: ${errorText}`;
              }
            }
          }
        } catch (e) {
          console.error("Error parsing error response:", e);
        }
        
        throw new Error(errorMessage);
      }
      
      const data = await response.json();
      console.log("Users data from API:", data);
      
      // Process the data from API
      if (Array.isArray(data)) {
        // Filter out the current user and handle empty/null fields
        const filteredUsers = data
          .filter((user: any) => user && user.id !== userId)
          .map((user: any) => ({
            id: user.id || 0,
            first_name: user.first_name || "",
            last_name: user.last_name || "",
            nickname: user.nickname || "",
            email: user.email || "",
            has_messages: user.has_messages || false,
            last_message_time: user.last_message_time || "",
            unread_count: user.unread_count || 0
          }));
        
        console.log("Filtered users:", filteredUsers);
        setUsers(filteredUsers);
      } else {
        console.error("Users data is not an array:", data);
        setError("Invalid users data format");
      }
      
      setIsLoading(false); // Finish loading after users are loaded
    } catch (err) {
      console.error("Error fetching or processing users:", err);
      setError(err instanceof Error ? err.message : "Unable to load users. Backend server may be unavailable."); 
      setUsers([]); // Set empty array instead of using fallback
      setIsLoading(false); // Finish loading on error
    }
  }, [userId]);

  // Fetch private conversation
  const fetchPrivateConversation = async (userId: number) => {
    if (!selectedUser) return;
    
    try {
      setIsLoading(true); // Set loading state while fetching
      
      const response = await fetch(`http://localhost:8080/api/private-messages/user/${selectedUser.id}`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`Error fetching conversation: ${response.status}`);
      }
      
      const data = await response.json();
      
      // Ensure data is an array before setting it
      if (Array.isArray(data)) {
        setPrivateMessages(data);
        
        // Mark messages as read
        data.forEach((message: PrivateMessage) => {
          if (message && message.recipient_id === userId && !message.is_read && message.id) {
            sendReadReceipt(message.id, message.sender_id);
          }
        });
      } else {
        // If data is not an array, set empty array
        console.error("Private conversation data is not an array:", data);
        setPrivateMessages([]);
      }
      
      setIsLoading(false); // Set loading to false after successful fetch
    } catch (err) {
      console.error("Error fetching private conversation:", err);
      setError("Failed to load conversation");
      setPrivateMessages([]); // Set empty array on error
      setIsLoading(false);
    }
  };

  // Send read receipt
  const sendReadReceipt = (messageId: number, senderId: number) => {
    if (!privateWsRef.current || !isPrivateConnected) return;
    
    try {
      privateWsRef.current.send(JSON.stringify({
        type: "read",
        message: {
          id: messageId,
          sender_id: senderId
        }
      }));
    } catch (err) {
      console.error("Error sending read receipt:", err);
    }
  };

  // Handle typing indicator
  const handleTyping = () => {
    if (!privateWsRef.current || !isPrivateConnected || !selectedUser) return;
    
    // Only send typing indicator if not already typing
    if (!isTyping) {
      setIsTyping(true);
      
      try {
        privateWsRef.current.send(JSON.stringify({
          type: "typing",
          message: {
            recipient_id: selectedUser.id
          }
        }));
      } catch (err) {
        console.error("Error sending typing indicator:", err);
      }
    }
    
    // Reset typing timeout
    if (typingTimeoutRef.current) {
      clearTimeout(typingTimeoutRef.current);
    }
    
    // Set timeout to stop typing indicator after 3 seconds
    typingTimeoutRef.current = setTimeout(() => {
      setIsTyping(false);
    }, 3000);
  };

  // Connect to WebSocket when authenticated
  useEffect(() => {
    if (!userId) return;

    const connectWebSocket = () => {
      console.log("Connecting to WebSocket...");
      
      // Create WebSocket connection
      const ws = new WebSocket("ws://localhost:8080/api/ws");

      // Connection opened
      ws.onopen = () => {
        console.log("WebSocket connected");
        setIsConnected(true);
        setError(null);
      };

      // Listen for messages
      ws.onmessage = (event) => {
        try {
          const message = JSON.parse(event.data);
          console.log("Message received:", message);
          
          // Handle ping message
          if (message.type === "ping") {
            // Respond with pong
            ws.send(JSON.stringify({ type: "pong" }));
            return;
          }
          
          // Add message to state if it's not already there
          setMessages(prev => {
            // Check if message already exists to avoid duplicates
            // Use more reliable criteria to detect duplicates
            const exists = prev.some(m => 
              m.content === message.content && 
              m.sender_id === message.sender_id &&
              Math.abs(new Date(m.timestamp).getTime() - new Date(message.timestamp).getTime()) < 5000
            );
            
            if (exists) return prev;

            // Avoid adding your own message again since we already added it when sent
            if (message.sender_id === userId && 
                prev.some(m => 
                  m.content === message.content && 
                  m.sender_id === userId &&
                  Math.abs(new Date(m.timestamp).getTime() - new Date().getTime()) < 10000
                )) {
              return prev;
            }
            
            return [...prev, message];
          });
        } catch (err) {
          console.error("Error parsing message:", err);
        }
      };

      // Connection closed
      ws.onclose = () => {
        console.log("WebSocket disconnected");
        setIsConnected(false);
        
        // Try to reconnect after a delay
        setTimeout(connectWebSocket, 3000);
      };

      // Connection error
      ws.onerror = (error) => {
        console.error("WebSocket error:", error);
        setError("Connection error");
      };

      // Store the WebSocket reference
      wsRef.current = ws;
      
      // Set up ping interval to keep connection alive
      const pingInterval = setInterval(() => {
        if (ws && ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ type: "ping" }));
        }
      }, 30000); // Send ping every 30 seconds
      
      return () => clearInterval(pingInterval);
    };

    const wsConnection = connectWebSocket();

    // Clean up on unmount
    return () => {
      if (wsRef.current) {
        wsRef.current.close();
      }
      // Any additional cleanup from connectWebSocket
      if (wsConnection && typeof wsConnection === 'function') {
        wsConnection();
      }
    };
  }, [userId]);

  // Connect to private WebSocket when a user is selected
  useEffect(() => {
    if (!userId || !selectedUser) return;
    
    // We no longer need to fetch conversation history here
    // as it will be sent through the WebSocket connection
    // fetchPrivateConversation(selectedUser.id);

    const connectPrivateWebSocket = () => {
      console.log("Connecting to private WebSocket...");
      
      // Close existing connection if any
      if (privateWsRef.current) {
        try {
          privateWsRef.current.close(1000, "Switching to new user");
        } catch (err) {
          console.error("Error closing existing WebSocket:", err);
        }
        privateWsRef.current = null;
      }
      
      try {
        // Create WebSocket connection with the selected user ID
        const ws = new WebSocket(`ws://localhost:8080/api/private-messages/ws?recipient_id=${selectedUser.id}`);
        
        // Connection opened
        ws.onopen = () => {
          console.log("Private WebSocket connected");
          setIsPrivateConnected(true);
          setError(null);
          
          // Clear previous messages while waiting for history
          setPrivateMessages([]);
          setIsLoading(true);
          
          // Set a timeout to stop loading if history isn't received
          const historyTimeout = setTimeout(() => {
            setIsLoading(false);
            // If we still don't have messages, try the old method as fallback
            if (privateMessages.length === 0) {
              console.log("History not received via WebSocket, falling back to API call");
              fetchPrivateConversation(selectedUser.id);
            }
          }, 5000); // 5 second timeout
          
          // Store the timeout ID so we can clear it when history is received
          // We'll use a ref to store it
          historyTimeoutRef.current = historyTimeout;
        };
        
        // Listen for messages
        ws.onmessage = (event) => {
          try {
            const message = JSON.parse(event.data);
            console.log("Private message received:", message);
            
            // Handle ping message
            if (message.type === "ping") {
              // Respond with pong
              ws.send(JSON.stringify({ type: "pong" }));
              return;
            }
            
            // Handle different message types
            switch (message.type) {
              case "history":
                // Handle conversation history
                if (Array.isArray(message.messages)) {
                  console.log("Received conversation history:", message.messages.length, "messages");
                  
                  // Clear the history timeout since we received the data
                  if (historyTimeoutRef.current) {
                    clearTimeout(historyTimeoutRef.current);
                    historyTimeoutRef.current = null;
                  }
                  
                  // Filter messages to ensure they belong to the current conversation
                  const filteredMessages = message.messages.filter(msg => 
                    (msg.sender_id === userId && msg.recipient_id === selectedUser?.id) || 
                    (msg.sender_id === selectedUser?.id && msg.recipient_id === userId)
                  );
                  
                  console.log("Filtered conversation history:", filteredMessages.length, "messages");
                  
                  setPrivateMessages(filteredMessages);
                  setIsLoading(false); // Set loading to false after receiving history
                  
                  // Mark messages as read on the client side
                  filteredMessages.forEach((msg: PrivateMessage) => {
                    if (msg && msg.recipient_id === userId && !msg.is_read && msg.id) {
                      // No need to send read receipt as backend already marked them as read
                      // Just update the UI state
                      setPrivateMessages(prev => 
                        prev.map(m => 
                          m.id === msg.id ? { ...m, is_read: true } : m
                        )
                      );
                    }
                  });
                  
                  // Send a read_all message to ensure all messages are marked as read
                  if (selectedUser) {
                    try {
                      ws.send(JSON.stringify({
                        type: "read_all",
                        message: {
                          sender_id: selectedUser.id,
                          recipient_id: userId
                        }
                      }));
                      console.log("Sent read_all after receiving history");
                    } catch (err) {
                      console.error("Error sending read_all after history:", err);
                    }
                  }
                } else {
                  setIsLoading(false); // Also set loading to false if no messages
                }
                break;
                
              case "text":
                // Handle incoming private message
                if (message.message) {
                  console.log("Received private message:", message);
                  
                  // Update message list if it's for the current conversation
                  setPrivateMessages(prev => {
                    // Check if this message is for the current conversation
                    if (selectedUser) {
                      const isForCurrentConversation = 
                        (message.message.sender_id === userId && message.message.recipient_id === selectedUser?.id) ||
                        (message.message.sender_id === selectedUser?.id && message.message.recipient_id === userId);
                        
                      if (!isForCurrentConversation) {
                        console.log("Message not for current conversation, ignoring in UI");
                        
                        // If it's a message from another user, show notification and update unread count
                        if (message.message.sender_id !== userId && message.message.recipient_id === userId) {
                          // Find the sender in users list
                          const sender = users.find(u => u.id === message.message.sender_id);
                          const senderName = sender ? formatUserName(sender) : "Someone";
                          
                          // Show notification
                          showNotification(senderName, message.message.content, message.message.sender_id);
                          
                          // Update the sender's last_message_time and has_messages
                          setUsers(prevUsers => {
                            return prevUsers.map(user => {
                              if (user.id === message.message.sender_id) {
                                return {
                                  ...user,
                                  last_message_time: new Date().toISOString(),
                                  has_messages: true
                                };
                              }
                              return user;
                            });
                          });
                          
                          // Fetch latest user list to get accurate unread counts
                          fetchUsers();
                        }
                        
                        // Don't add to current conversation
                        return prev;
                      }
                    }
                    
                    // First check by ID if available
                    if (message.message && message.message.id) {
                      const exists = prev.some(m => m.id === message.message.id);
                      if (exists) return prev;
                    }
                    
                    // Otherwise check by content and timestamp
                    const isDuplicate = prev.some(m => 
                      m.content === message.message.content && 
                      m.sender_id === message.message.sender_id &&
                      m.recipient_id === message.message.recipient_id
                    );
                    
                    if (isDuplicate) {
                      console.log("Duplicate message detected, not adding to UI");
                      return prev;
                    }
                    
                    // Add the message
                    return [...prev, message.message];
                  });
                }
                break;
                
              case "read":
                // Update read status of message
                if (message.message && message.message.id) {
                  // Only update read status for messages in the current conversation
                  const isForCurrentConversation = selectedUser && message.message.sender_id === userId;
                  
                  if (isForCurrentConversation) {
                    setPrivateMessages(prev => 
                      prev.map(m => 
                        m.id === message.message.id ? { ...m, is_read: true } : m
                      )
                    );
                  }
                }
                break;
                
              case "typing":
                // Update typing status
                if (message.message && message.message.sender_id) {
                  // Only update typing status for the current conversation
                  const isForCurrentConversation = 
                    selectedUser && message.message.sender_id === selectedUser.id && 
                    message.message.recipient_id === userId;
                  
                  if (isForCurrentConversation) {
                    setTypingUsers(prev => ({
                      ...prev,
                      [message.message.sender_id]: true
                    }));
                    
                    // Clear typing status after 3 seconds
                    setTimeout(() => {
                      setTypingUsers(prev => ({
                        ...prev,
                        [message.message.sender_id]: false
                      }));
                    }, 3000);
                  }
                }
                break;
            }
          } catch (err) {
            console.error("Error parsing private message:", err);
          }
        };
        
        // Connection closed
        ws.onclose = (event) => {
          console.log("Private WebSocket disconnected", event.code, event.reason);
          setIsPrivateConnected(false);
          
          // Try to reconnect after a delay if not closed intentionally
          if (event.code !== 1000) {
            setTimeout(connectPrivateWebSocket, 3000);
          }
        };
        
        // Connection error
        ws.onerror = (error) => {
          console.error("Private WebSocket error:", error);
          setError("Private connection error");
        };
        
        // Store the WebSocket reference
        privateWsRef.current = ws;
        
        // Set up ping interval to keep connection alive
        const pingInterval = setInterval(() => {
          if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: "ping" }));
          }
        }, 30000); // Send ping every 30 seconds
        
        return () => clearInterval(pingInterval);
      } catch (err) {
        console.error("Error creating private WebSocket:", err);
        setError("Failed to connect to private chat");
        setIsPrivateConnected(false);
      }
    };
    
    const privateWsConnection = connectPrivateWebSocket();
    
    // Clean up
    return () => {
      if (privateWsRef.current) {
        try {
          // Use code 1000 for normal closure
          privateWsRef.current.close(1000, "User changed or component unmounted");
        } catch (err) {
          console.error("Error closing private WebSocket:", err);
        }
        privateWsRef.current = null;
        setIsPrivateConnected(false);
      }
      
      // Clear typing timeout
      if (typingTimeoutRef.current) {
        clearTimeout(typingTimeoutRef.current);
      }
      
      // Clear history timeout
      if (historyTimeoutRef.current) {
        clearTimeout(historyTimeoutRef.current);
        historyTimeoutRef.current = null;
      }
      
      // Clean up ping interval
      if (privateWsConnection && typeof privateWsConnection === 'function') {
        privateWsConnection();
      }
    };
  }, [userId, selectedUser, activeChat, users]);

  // Scroll to bottom when messages change
  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, privateMessages, activeChat]);

  // Handle user selection
  const handleUserSelect = (user: User) => {
    setSelectedUser(user);
    setActiveChat("private");
    
    // Reset unread count for this user in the UI immediately
    setUsers(prevUsers => {
      return prevUsers.map(u => {
        if (u.id === user.id) {
          return {
            ...u,
            unread_count: 0
          };
        }
        return u;
      });
    });
    
    // Mark messages as read in the backend by sending a special read receipt
    if (privateWsRef.current && isPrivateConnected) {
      try {
        // Send a special message to mark all messages from this user as read
        privateWsRef.current.send(JSON.stringify({
          type: "read_all",
          message: {
            sender_id: user.id,
            recipient_id: userId
          }
        }));
      } catch (err) {
        console.error("Error sending read_all receipt:", err);
      }
    }
    
    // Fetch the latest user list after a short delay to ensure backend has updated
    setTimeout(() => {
      fetchUsers();
    }, 500);
    
    // On mobile, hide users list after selection
    if (window.innerWidth < 768) {
      setShowUsersList(false);
    }
  };

  // Toggle between global and private chat
  const toggleChat = (chatType: "global" | "private") => {
    setActiveChat(chatType);
  };

  // Send message
  const handleSendMessage = (e: React.FormEvent) => {
    e.preventDefault();
    
    if (!newMessage.trim()) return;
    
    if (activeChat === "global" && wsRef.current && isConnected) {
      // Send global message
      const messageData = {
        content: newMessage
      };
      
      try {
        wsRef.current.send(JSON.stringify(messageData));
        
        // Optimistically add message to UI for better UX
        const tempMessage: Message = {
          content: newMessage,
          sender: userName || "You",
          sender_id: userId!,
          timestamp: new Date().toISOString()
        };
        
        setMessages(prev => [...prev, tempMessage]);
      } catch (err) {
        console.error("Error sending global message:", err);
        setError("Failed to send message. Please try again.");
      }
    } else if (activeChat === "private" && privateWsRef.current && isPrivateConnected && selectedUser) {
      // Send private message
      const messageData = {
        type: "text",
        message: {
          content: newMessage,
          recipient_id: selectedUser.id
        }
      };
      
      try {
        privateWsRef.current.send(JSON.stringify(messageData));
        
        // Optimistically add message to UI
        const tempMessage: PrivateMessage = {
          content: newMessage,
          sender_id: userId!,
          recipient_id: selectedUser.id,
          timestamp: new Date().toISOString(),
          sender_name: userName || "You",
          is_read: false
        };
        
        setPrivateMessages(prev => [...prev, tempMessage]);
        
        // Update the selected user's last_message_time and has_messages
        setUsers(prevUsers => {
          return prevUsers.map(user => {
            if (user.id === selectedUser.id) {
              return {
                ...user,
                last_message_time: new Date().toISOString(),
                has_messages: true
              };
            }
            return user;
          });
        });
      } catch (err) {
        console.error("Error sending private message:", err);
        setError("Failed to send private message. Please try again.");
      }
    } else if (!isConnected && activeChat === "global") {
      setError("Not connected to chat server. Please wait or refresh the page.");
    } else if (!isPrivateConnected && activeChat === "private") {
      setError("Not connected to private chat. Please select a user again.");
    }
    
    // Clear input and typing status
    setNewMessage("");
    setIsTyping(false);
    if (typingTimeoutRef.current) {
      clearTimeout(typingTimeoutRef.current);
    }
  };

  // Format timestamp
  const formatTime = (timestamp: string) => {
    const date = new Date(timestamp);
    return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  };

  // Format user display name
  const formatUserName = (user: User) => {
    // Check if user exists
    if (!user) return "Unknown User";
    
    // First and last name available
    if (user.first_name && user.last_name) {
      return `${user.first_name} ${user.last_name}`.trim();
    } 
    
    // Only first name available
    if (user.first_name && !user.last_name) {
      return user.first_name;
    }
    
    // Only last name available
    if (!user.first_name && user.last_name) {
      return user.last_name;
    }
    
    // Use nickname if available
    if (user.nickname) {
      return user.nickname;
    }
    
    // Fall back to email
    if (user.email) {
      return user.email;
    }
    
    // Last resort
    return "User #" + user.id;
  };

  // Toggle users list visibility (for mobile)
  const toggleUsersList = () => {
    setShowUsersList(!showUsersList);
  };

  // Fetch users list when userId changes and set up polling
  useEffect(() => {
    if (userId) {
      // Check auth status before fetching users
      checkAuthStatus().then((isAuthenticated) => {
        if (isAuthenticated) {
          fetchUsers();
          
          // Set up polling to refresh users list every 5 seconds
          const intervalId = setInterval(() => {
            fetchUsers();
          }, 5000);
          
          // Clean up interval on unmount
          return () => clearInterval(intervalId);
        } else {
          setError("Authentication failed. Please log in again.");
          router.push("/login");
        }
      });
    }
  }, [userId, fetchUsers, router]);

  // Check authentication status
  const checkAuthStatus = async () => {
    try {
      const response = await fetch("http://localhost:8080/api/auth/check", {
        credentials: "include",
      });
      
      if (!response.ok) {
        return false;
      }
      
      const data = await response.json();
      console.log("Auth check response:", data);
      return data.authenticated === true;
    } catch (err) {
      console.error("Auth check error:", err);
      return false;
    }
  };

  // Request notification permission
  useEffect(() => {
    const requestNotificationPermission = async () => {
      if (typeof Notification !== 'undefined') {
        try {
          const permission = await Notification.requestPermission();
          setNotificationPermission(permission);
        } catch (err) {
          console.error("Error requesting notification permission:", err);
        }
      }
    };

    requestNotificationPermission();
    
    // Fetch latest unread counts when the page loads
    if (userId) {
      fetchUsers();
    }
    
    // Listen for visibility change to refresh data when tab becomes visible
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'visible' && userId) {
        console.log('Tab became visible, refreshing users list');
        fetchUsers();
        
        // If user is currently in a private chat, mark messages as read
        if (activeChat === "private" && selectedUser && privateWsRef.current && isPrivateConnected) {
          try {
            // Send a special message to mark all messages from this user as read
            privateWsRef.current.send(JSON.stringify({
              type: "read_all",
              message: {
                sender_id: selectedUser.id,
                recipient_id: userId
              }
            }));
            console.log('Marked messages as read on visibility change');
          } catch (err) {
            console.error("Error sending read_all receipt on visibility change:", err);
          }
        }
      }
    };
    
    document.addEventListener('visibilitychange', handleVisibilityChange);
    
    return () => {
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    };
  }, [userId, fetchUsers]);

  // Show notification
  const showNotification = (sender: string, message: string, senderId?: number) => {
    // Don't show notification if user is already viewing this conversation
    if (activeChat === "private" && selectedUser && selectedUser.id === senderId && document.visibilityState === 'visible') {
      console.log("User already viewing conversation, not showing notification");
      return;
    }
    
    if (notificationPermission === "granted" && typeof Notification !== 'undefined') {
      try {
        const notification = new Notification("New message from " + sender, {
          body: message,
          icon: "/favicon.ico"
        });

        // Close notification after 5 seconds
        setTimeout(() => notification.close(), 5000);

        // Focus window when notification is clicked
        notification.onclick = () => {
          window.focus();
          
          // If sender ID is provided, open that conversation
          if (senderId) {
            const user = users.find(u => u.id === senderId);
            if (user) {
              handleUserSelect(user);
            }
          }
        };
      } catch (err) {
        console.error("Error showing notification:", err);
      }
    }
  };

  // Loading state
  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-gray-50 p-2 md:p-4">
      <div className="max-w-6xl mx-auto bg-white rounded-lg shadow overflow-hidden">
        <div className="flex h-[calc(100vh-2rem)]">
          {/* Users list sidebar - hidden on mobile by default */}
          <div className={`${showUsersList ? 'block' : 'hidden'} md:block w-full md:w-64 border-r bg-gray-50 overflow-y-auto`}>
            <div className="p-4 border-b bg-blue-50">
              <h2 className="text-lg font-semibold text-blue-800 flex items-center">
                <Users className="h-5 w-5 mr-2" />
                Users
              </h2>
              {/* Add a refresh button */}
              <div className="flex justify-end">
                <button 
                  onClick={fetchUsers} 
                  className="text-xs text-blue-600 hover:text-blue-800"
                >
                  Refresh List
                </button>
              </div>
            </div>
            
            <div className="p-2">
              {users.length === 0 ? (
                <div className="text-center text-gray-500 py-4">
                  <p>No users found</p>
                  <a 
                    href="http://localhost:8080/api/dev/create-test-users" 
                    target="_blank" 
                    rel="noopener noreferrer"
                    className="text-xs text-blue-600 hover:underline mt-2 inline-block"
                  >
                    Create Test Users
                  </a>
                  {/* Debug info */}
                  <div className="mt-3 text-xs text-left bg-gray-100 p-2 rounded">
                    <p>Debug Info:</p>
                    <p>Current user ID: {userId || 'Not set'}</p>
                    <p>Is loading: {isLoading ? 'Yes' : 'No'}</p>
                    <p>Error: {error || 'None'}</p>
                  </div>
                </div>
              ) : (
                <ul>
                  {users
                    .sort((a, b) => {
                      // First sort by has_messages (users with messages first)
                      if (a.has_messages && !b.has_messages) return -1;
                      if (!a.has_messages && b.has_messages) return 1;
                      
                      // Then sort by last_message_time (most recent first)
                      if (a.last_message_time && b.last_message_time) {
                        return new Date(b.last_message_time).getTime() - new Date(a.last_message_time).getTime();
                      }
                      
                      // Then sort by unread messages
                      if (a.unread_count && b.unread_count) {
                        return b.unread_count - a.unread_count;
                      }
                      
                      // Finally sort by name
                      const aName = formatUserName(a).toLowerCase();
                      const bName = formatUserName(b).toLowerCase();
                      return aName.localeCompare(bName);
                    })
                    .map(user => (
                      <li 
                        key={user.id} 
                        className={`p-2 rounded-md mb-1 cursor-pointer hover:bg-blue-50 transition-colors ${
                          selectedUser?.id === user.id ? 'bg-blue-100' : ''
                        }`}
                        onClick={() => handleUserSelect(user)}
                      >
                        <div className="flex items-center w-full">
                          <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                            {((user.first_name && user.first_name.charAt(0)) || 
                             (user.last_name && user.last_name.charAt(0)) || 
                             (user.email && user.email.charAt(0)) || 
                             '#').toUpperCase()}
                          </div>
                          <div className="text-sm font-medium flex-grow">{formatUserName(user)}</div>
                          {user.unread_count > 0 && (
                            <div className="bg-red-500 text-white rounded-full px-2 py-1 text-xs font-bold">
                              {user.unread_count}
                            </div>
                          )}
                        </div>
                      </li>
                    ))}
                </ul>
              )}
            </div>
          </div>
          
          {/* Chat area */}
          <div className="flex-1 flex flex-col">
            {/* Header */}
            <div className="border-b p-3 bg-blue-50 flex justify-between items-center">
              <div className="flex">
                {/* Mobile toggle for users list */}
                <button 
                  className="md:hidden mr-2 p-1 rounded hover:bg-blue-100 text-blue-800"
                  onClick={toggleUsersList}
                >
                  {showUsersList ? <X className="h-5 w-5" /> : <Users className="h-5 w-5" />}
                </button>
                
                <div>
                  <h1 className="text-xl font-semibold text-blue-800 flex items-center">
                    {activeChat === "global" ? (
                      <>
                        <Globe className="h-5 w-5 mr-2" />
                        Global Chat
                      </>
                    ) : (
                      <>
                        <MessageSquare className="h-5 w-5 mr-2" />
                        {selectedUser ? formatUserName(selectedUser) : "Private Chat"}
                      </>
                    )}
                  </h1>
                  {userName && (
                    <p className="text-sm text-blue-600">Welcome, {userName}!</p>
                  )}
                </div>
              </div>
              
              <div className="flex items-center">
                {/* Chat type toggle buttons */}
                <button 
                  className={`px-3 py-1 rounded-md mr-2 text-sm ${
                    activeChat === "global" 
                      ? "bg-blue-500 text-white" 
                      : "bg-gray-200 text-gray-700 hover:bg-gray-300"
                  }`}
                  onClick={() => toggleChat("global")}
                >
                  <Globe className="h-4 w-4 inline mr-1" />
                  Global
                </button>
                
                <button 
                  className={`px-3 py-1 rounded-md text-sm ${
                    activeChat === "private" 
                      ? "bg-blue-500 text-white" 
                      : "bg-gray-200 text-gray-700 hover:bg-gray-300"
                  }`}
                  onClick={() => toggleChat("private")}
                  disabled={!selectedUser}
                >
                  <MessageSquare className="h-4 w-4 inline mr-1" />
                  Private
                </button>
                
                {/* Add Improved Chat button */}
                {/* <button 
                  className="px-3 py-1 rounded-md ml-2 text-sm bg-green-500 text-white hover:bg-green-600"
                  onClick={() => router.push('/chats/improved')}
                >
                  Improved Chat
                </button> */}
                
                {/* Connection status */}
                <div className="text-sm ml-3">
                  {activeChat === "global" ? (
                    isConnected ? (
                      <span className="text-green-500 flex items-center">
                        <span className="h-2 w-2 rounded-full bg-green-500 mr-1"></span>
                      </span>
                    ) : (
                      <span className="text-red-500 flex items-center">
                        <span className="h-2 w-2 rounded-full bg-red-500 mr-1"></span>
                      </span>
                    )
                  ) : (
                    isPrivateConnected ? (
                      <span className="text-green-500 flex items-center">
                        <span className="h-2 w-2 rounded-full bg-green-500 mr-1"></span>
                      </span>
                    ) : (
                      <span className="text-red-500 flex items-center">
                        <span className="h-2 w-2 rounded-full bg-red-500 mr-1"></span>
                      </span>
                    )
                  )}
                </div>
              </div>
            </div>

            {/* Error message */}
            {error && (
              <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative m-4">
                <strong className="font-bold">Error: </strong>
                <span className="block sm:inline">{error}</span>
                <button 
                  className="absolute top-0 bottom-0 right-0 px-4 py-3"
                  onClick={() => setError(null)}
                >
                  <span className="text-red-500 hover:text-red-800">×</span>
                </button>
              </div>
            )}

            {/* Messages Area */}
            <div className="flex-1 overflow-y-auto p-4 bg-gray-50">
              {activeChat === "global" ? (
                // Global Chat Messages
                (!messages || messages.length === 0) ? (
                  <div className="flex items-center justify-center h-full text-gray-400">
                    No messages yet. Be the first to say hello!
                  </div>
                ) : (
                  messages.map((message, index) => {
                    const isCurrentUser = message.sender_id === userId;
                    const isSystem = message.sender === "System";
                    
                    // System message
                    if (isSystem) {
                      return (
                        <div key={`system-${index}`} className="text-center my-2">
                          <span className="bg-gray-100 text-gray-500 text-xs px-2 py-1 rounded-full">
                            {message.content}
                            <span className="ml-2 text-gray-400">
                              {formatTime(message.timestamp)}
                            </span>
                          </span>
                        </div>
                      );
                    }
                    
                    // User message
                    return (
                      <div
                        key={`msg-${index}`}
                        className={`flex items-start mb-4 ${
                          isCurrentUser ? "justify-end" : "justify-start"
                        }`}
                      >
                        {!isCurrentUser && (
                          <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                            {message.sender.charAt(0).toUpperCase()}
                          </div>
                        )}
                        <div
                          className={`max-w-[70%] ${
                            isCurrentUser
                              ? "bg-blue-500 text-white rounded-tl-lg rounded-tr-lg rounded-bl-lg"
                              : "bg-gray-200 text-gray-800 rounded-tl-lg rounded-tr-lg rounded-br-lg"
                          } px-3 py-2 shadow-sm`}
                        >
                          {!isCurrentUser && (
                            <div className="font-semibold text-xs mb-1">{message.sender}</div>
                          )}
                          <div>{message.content}</div>
                          <div
                            className={`text-xs mt-1 ${
                              isCurrentUser ? "text-blue-100" : "text-gray-500"
                            }`}
                          >
                            {formatTime(message.timestamp)}
                          </div>
                        </div>
                      </div>
                    );
                  })
                )
              ) : (
                // Private Chat Messages
                !selectedUser ? (
                  <div className="flex items-center justify-center h-full text-gray-400">
                    Select a user to start a private conversation
                  </div>
                ) : privateMessages.length === 0 ? (
                  <div className="flex items-center justify-center h-full text-gray-400">
                    No messages yet. Start a conversation with {formatUserName(selectedUser)}!
                  </div>
                ) : (
                  <>
                    {privateMessages.map((message, index) => {
                      const isCurrentUser = message.sender_id === userId;
                      
                      return (
                        <div
                          key={`private-msg-${index}`}
                          className={`flex items-start mb-4 ${
                            isCurrentUser ? "justify-end" : "justify-start"
                          }`}
                        >
                          {!isCurrentUser && selectedUser && (
                            <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                              {selectedUser && ((selectedUser.first_name && selectedUser.first_name.charAt(0)) || 
                               (selectedUser.last_name && selectedUser.last_name.charAt(0)) || 
                               (selectedUser.email && selectedUser.email.charAt(0)) || 
                               '#').toUpperCase()}
                            </div>
                          )}
                          <div
                            className={`max-w-[70%] ${
                              isCurrentUser
                                ? "bg-blue-500 text-white rounded-tl-lg rounded-tr-lg rounded-bl-lg"
                                : "bg-gray-200 text-gray-800 rounded-tl-lg rounded-tr-lg rounded-br-lg"
                            } px-3 py-2 shadow-sm`}
                          >
                            <div>{message.content}</div>
                            <div
                              className={`text-xs mt-1 flex items-center justify-between ${
                                isCurrentUser ? "text-blue-100" : "text-gray-500"
                              }`}
                            >
                              <span>{message.timestamp ? formatTime(message.timestamp) : "Sending..."}</span>
                              {isCurrentUser && (
                                <span className="ml-2">
                                  {message.is_read ? (
                                    <CheckCheck className="h-3 w-3 inline" />
                                  ) : (
                                    <Check className="h-3 w-3 inline" />
                                  )}
                                </span>
                              )}
                            </div>
                          </div>
                        </div>
                      );
                    })}
                    
                    {/* Typing indicator */}
                    {selectedUser && typingUsers[selectedUser.id] && (
                      <div className="flex items-start mb-4 justify-start">
                        <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                          {selectedUser && ((selectedUser.first_name && selectedUser.first_name.charAt(0)) || 
                           (selectedUser.last_name && selectedUser.last_name.charAt(0)) || 
                           (selectedUser.email && selectedUser.email.charAt(0)) || 
                           '#').toUpperCase()}
                        </div>
                        <div className="bg-gray-200 text-gray-800 rounded-tl-lg rounded-tr-lg rounded-br-lg px-3 py-2 shadow-sm">
                          <div className="flex space-x-1">
                            <div className="w-2 h-2 bg-gray-500 rounded-full animate-bounce" style={{ animationDelay: "0ms" }}></div>
                            <div className="w-2 h-2 bg-gray-500 rounded-full animate-bounce" style={{ animationDelay: "150ms" }}></div>
                            <div className="w-2 h-2 bg-gray-500 rounded-full animate-bounce" style={{ animationDelay: "300ms" }}></div>
                          </div>
                        </div>
                      </div>
                    )}
                  </>
                )
              )}
              <div ref={messagesEndRef} />
            </div>

            {/* Message input */}
            <div className="p-3 border-t">
              <form onSubmit={handleSendMessage} className="flex gap-2">
                <input
                  type="text"
                  value={newMessage}
                  onChange={(e) => {
                    setNewMessage(e.target.value);
                    if (activeChat === "private" && selectedUser) {
                      handleTyping();
                    }
                  }}
                  placeholder={
                    activeChat === "global" 
                      ? "Type your message to everyone..." 
                      : selectedUser 
                        ? `Type your message to ${formatUserName(selectedUser)}...` 
                        : "Select a user first"
                  }
                  disabled={
                    (activeChat === "global" && !isConnected) || 
                    (activeChat === "private" && (!selectedUser || !isPrivateConnected))
                  }
                  className="flex-grow p-2 border rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
                />
                <button
                  type="submit"
                  disabled={
                    !newMessage.trim() || 
                    (activeChat === "global" && !isConnected) || 
                    (activeChat === "private" && (!selectedUser || !isPrivateConnected))
                  }
                  className="bg-blue-500 text-white p-2 rounded-md hover:bg-blue-600 focus:outline-none focus:ring-2 focus:ring-blue-500 disabled:bg-gray-300 disabled:cursor-not-allowed"
                >
                  <Send className="h-5 w-5" />
                </button>
              </form>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}